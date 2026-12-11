// Command tactly-server runs Tactly as a self-hosted web app (PWA) so it can
// be used from any browser, including phones.
//
//	tactly-server                          # serve on :8080 with ./data
//	tactly-server -addr 127.0.0.1:9000 -data /var/lib/tactly
//	tactly-server reset-password           # set a new login password
//	tactly-server healthcheck              # exit 0 when the server is healthy
//	tactly-server version
//
// Every flag can also be set through environment variables (see -h).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Pi3-l22/tactly/frontend"
	"github.com/Pi3-l22/tactly/internal/api"
	"github.com/Pi3-l22/tactly/internal/app"
	"github.com/Pi3-l22/tactly/internal/paths"
	"github.com/Pi3-l22/tactly/internal/version"
)

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println("tactly-server", version.String())
			return
		case "reset-password":
			os.Exit(resetPassword(os.Args[2:]))
		case "healthcheck":
			os.Exit(healthcheck())
		case "serve":
			os.Args = append(os.Args[:1], os.Args[2:]...)
		}
	}
	os.Exit(serve())
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(level))
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl}))
}

func serve() int {
	flags := flag.NewFlagSet("tactly-server", flag.ExitOnError)
	addr := flags.String("addr", env("TACTLY_ADDR", ":8080"), "listen address (TACTLY_ADDR)")
	dataDir := flags.String("data", "", "data directory (TACTLY_DATA_DIR, default ./data)")
	password := flags.String("password", "", "login password; overrides the stored one (TACTLY_PASSWORD)")
	noAuth := flags.Bool("no-auth", envBool("TACTLY_NO_AUTH"), "disable login, e.g. behind an authenticating proxy (TACTLY_NO_AUTH)")
	trustProxy := flags.Bool("trust-proxy", envBool("TACTLY_TRUST_PROXY"), "trust X-Forwarded-* headers from a reverse proxy (TACTLY_TRUST_PROXY)")
	logLevel := flags.String("log-level", env("TACTLY_LOG_LEVEL", "info"), "debug, info, warn or error (TACTLY_LOG_LEVEL)")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Tactly self-hosted server %s\n\nUsage:\n  tactly-server [serve] [flags]\n  tactly-server reset-password [-data DIR]\n  tactly-server version\n\nFlags:\n", version.String())
		flags.PrintDefaults()
		fmt.Fprintln(flags.Output(), "\nTACTLY_SECRET_KEY sets the passphrase that encrypts stored API keys (default: data/secret.key).")
	}
	_ = flags.Parse(os.Args[1:])
	if *password == "" {
		*password = os.Getenv("TACTLY_PASSWORD")
	}
	logger := newLogger(*logLevel)
	dir := paths.ServerDataDir(*dataDir)

	application, err := app.New(app.Config{
		Mode: app.ModeServer, DataDir: dir, Version: version.Version, Logger: logger,
		SecretKey: os.Getenv("TACTLY_SECRET_KEY"),
	})
	if err != nil {
		logger.Error("cannot start", "error", err)
		return 1
	}
	defer application.Close()

	options := api.Options{App: application, Assets: frontend.Dist(), Logger: logger, SecurityHeaders: true}
	if !*noAuth {
		auth, generated, err := api.NewAuth(context.Background(), application.Store(), *password)
		if err != nil {
			logger.Error("cannot initialise authentication", "error", err)
			return 1
		}
		auth.TrustProxy = *trustProxy
		options.Auth = auth
		if generated != "" {
			fmt.Fprintf(os.Stderr, "\n  ┌──────────────────────────────────────────────┐\n  │  Tactly login password: %-20s │\n  │  Change it with `tactly-server reset-password` │\n  └──────────────────────────────────────────────┘\n\n", generated)
		}
	} else {
		logger.Warn("authentication is disabled; only expose this server on a trusted network")
	}

	server := &http.Server{
		Addr: *addr, Handler: api.NewHandler(options),
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second,
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.Error("cannot listen", "addr", *addr, "error", err)
		return 1
	}
	logger.Info("Tactly server started", "version", version.String(), "addr", listener.Addr().String(), "data", dir)

	errs := make(chan error, 1)
	go func() { errs <- server.Serve(listener) }()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errs:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
			return 1
		}
	case <-stop:
		logger.Info("shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}
	return 0
}

func resetPassword(args []string) int {
	flags := flag.NewFlagSet("reset-password", flag.ExitOnError)
	dataDir := flags.String("data", "", "data directory (TACTLY_DATA_DIR)")
	_ = flags.Parse(args)
	fmt.Fprint(os.Stderr, "New password (min. 8 characters): ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(os.Stderr, "no password entered")
		return 1
	}
	password := strings.TrimSpace(line)
	application, err := app.New(app.Config{Mode: app.ModeServer, DataDir: paths.ServerDataDir(*dataDir), Version: version.Version, SecretKey: os.Getenv("TACTLY_SECRET_KEY")})
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open data directory:", err)
		return 1
	}
	defer application.Close()
	if err := api.ResetPassword(context.Background(), application.Store(), password); err != nil {
		fmt.Fprintln(os.Stderr, "cannot reset password:", err)
		return 1
	}
	fmt.Fprintln(os.Stderr, "Password updated. All sessions have been signed out.")
	return 0
}

// healthcheck probes /healthz; used by the Docker HEALTHCHECK (the distroless
// image has no shell or curl).
func healthcheck() int {
	addr := env("TACTLY_ADDR", ":8080")
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

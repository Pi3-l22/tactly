// Command tactly is the desktop app (Windows, macOS, Linux) built with Wails.
// The UI talks to the same JSON API as the self-hosted server; the API is
// mounted inside the webview asset server, so no network port is opened.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pi3-l22/tactly/frontend"
	"github.com/Pi3-l22/tactly/internal/api"
	"github.com/Pi3-l22/tactly/internal/app"
	"github.com/Pi3-l22/tactly/internal/paths"
	"github.com/Pi3-l22/tactly/internal/version"
)

// streamEvent is the Wails event carrying generation progress.
const streamEvent = "tactly:generate"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	platform := &desktopPlatform{}

	core, err := app.New(app.Config{
		Mode: app.ModeDesktop, DataDir: paths.DesktopDataDir(), Version: version.Version, Logger: logger,
		UseKeyring: os.Getenv("TACTLY_NO_KEYRING") == "", SecretKey: os.Getenv("TACTLY_SECRET_KEY"), Platform: platform,
	})
	if err != nil {
		logger.Error("cannot open data directory", "error", err)
		showFatal(err)
		os.Exit(1)
	}

	var wails *application.App
	// `wails3 dev` sets FRONTEND_DEVSERVER_URL; static files then come from Vite.
	devServer := os.Getenv("FRONTEND_DEVSERVER_URL")
	var assets fs.FS
	if devServer == "" {
		assets = frontend.Dist()
	}
	var handler http.Handler = api.NewHandler(api.Options{
		App: core, Assets: assets, Logger: logger,
		Emit: func(event app.Event) {
			if wails != nil {
				wails.Event.Emit(streamEvent, event)
			}
		},
	})
	if devServer != "" {
		handler = withDevServer(handler, devServer)
	}

	var window *application.WebviewWindow
	wails = application.New(application.Options{
		Name:        "Tactly",
		Description: "AI-powered tactful replies with your own model",
		Assets:      application.AssetOptions{Handler: handler},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.pi3-l22.tactly",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.UnMinimise()
					window.Show()
					window.Focus()
				}
			},
		},
		OnShutdown: func() { _ = core.Close() },
	})
	platform.app = wails

	window = wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Tactly",
		Width:     1200,
		Height:    800,
		MinWidth:  380,
		MinHeight: 560,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 44,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(250, 250, 250),
		URL:              "/",
	})
	platform.window = window

	if err := wails.Run(); err != nil {
		logger.Error("application stopped with error", "error", err)
	}
}

// desktopPlatform implements app.Platform with native dialogs.
type desktopPlatform struct {
	app    *application.App
	window *application.WebviewWindow
}

func (p *desktopPlatform) SaveFile(_ context.Context, suggestedName string, data []byte) (string, error) {
	if p.app == nil {
		return "", errors.New("application is not ready")
	}
	dialog := p.app.Dialog.SaveFile().SetFilename(suggestedName).CanCreateDirectories(true)
	if ext := filepath.Ext(suggestedName); ext != "" {
		dialog = dialog.AddFilter("Tactly backup (*"+ext+")", "*"+ext)
	}
	if p.window != nil {
		dialog = dialog.AttachToWindow(p.window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil || strings.TrimSpace(path) == "" {
		return "", nil // treated as cancelled
	}
	if filepath.Ext(path) == "" {
		path += filepath.Ext(suggestedName)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (p *desktopPlatform) OpenPath(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

func (p *desktopPlatform) OpenURL(url string) error {
	if p.app == nil {
		return errors.New("application is not ready")
	}
	return p.app.Browser.OpenURL(url)
}

// showFatal reports startup errors when there is no console.
func showFatal(err error) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("powershell", "-NoProfile", "-Command",
			"Add-Type -AssemblyName PresentationFramework; [System.Windows.MessageBox]::Show('"+strings.ReplaceAll(err.Error(), "'", "")+"', 'Tactly')").Run()
	}
}

// withDevServer routes API calls to the backend and everything else to Vite.
func withDevServer(apiHandler http.Handler, devServer string) http.Handler {
	target, err := url.Parse(devServer)
	if err != nil {
		return apiHandler
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" {
			apiHandler.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

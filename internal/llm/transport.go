package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

const (
	maxResponseBytes = 8 << 20
	maxErrorBytes    = 16 << 10
	maxDetailRunes   = 300
)

type transport struct {
	cfg  Config
	http *http.Client
}

// NormalizeBaseURL validates a provider base URL. HTTPS is required for public
// hosts so API keys never travel in clear text; plain HTTP is accepted for
// loopback, private-network and *.local hosts used by Ollama, LM Studio, etc.
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperr.Invalid("baseURL", "base URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return "", apperr.Invalid("baseURL", "base URL is not a valid http(s) URL")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", apperr.Invalid("baseURL", "base URL must not contain a query or fragment")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
	case "http":
		if !IsLocalHost(parsed.Hostname()) {
			return "", apperr.Invalid("baseURL", "plain HTTP is only allowed for local or private-network hosts; use HTTPS")
		}
	default:
		return "", apperr.Invalid("baseURL", "base URL must start with http:// or https://")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	return strings.TrimRight(parsed.String(), "/"), nil
}

// IsLocalHost reports whether host is loopback, private, link-local or mDNS.
func IsLocalHost(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".internal") || host == "host.docker.internal" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		// Single-label names (e.g. "ollama" in docker compose) are not
		// resolvable on the public internet.
		return !strings.Contains(host, ".")
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func (t transport) endpoint(path string) string {
	return t.cfg.BaseURL + "/" + strings.TrimLeft(path, "/")
}

func (t transport) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, apperr.Wrap(apperr.Internal, err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, t.endpoint(path), reader)
	if err != nil {
		return nil, apperr.Wrap(apperr.ProviderUnreachable, err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("User-Agent", "Tactly")
	for key, value := range t.cfg.Headers {
		if strings.TrimSpace(key) != "" {
			request.Header.Set(key, value)
		}
	}
	return request, nil
}

// do sends request and returns the response for 2xx statuses. Callers own
// closing the body. ctx is the caller context used to classify cancellation.
func (t transport) do(ctx context.Context, request *http.Request) (*http.Response, error) {
	response, err := t.http.Do(request)
	if err != nil {
		return nil, classifyTransportError(ctx, err)
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBytes))
	return nil, classifyStatus(response.StatusCode, extractErrorDetail(body, t.cfg.APIKey))
}

func (t transport) doJSON(ctx context.Context, request *http.Request, target any) error {
	response, err := t.do(ctx, request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponseBytes)).Decode(target); err != nil {
		if ctxErr := contextError(ctx); ctxErr != nil {
			return ctxErr
		}
		return apperr.Wrap(apperr.ProviderError, err).WithDetail("response was not valid JSON")
	}
	return nil
}

// withTimeout derives the per-call context.
func (t transport) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, t.cfg.Timeout)
}

// readSSE calls onData for every `data:` payload until EOF or "[DONE]".
func readSSE(ctx context.Context, body io.Reader, onData func(event string, data []byte) error) error {
	scanner := bufio.NewScanner(io.LimitReader(body, maxResponseBytes*4))
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	event := ""
	var data bytes.Buffer
	flush := func() error {
		defer func() {
			data.Reset()
			event = ""
		}()
		payload := bytes.TrimSpace(data.Bytes())
		if len(payload) == 0 {
			return nil
		}
		if string(payload) == "[DONE]" {
			return io.EOF
		}
		return onData(event, payload)
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if err := flush(); err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
		case strings.HasPrefix(line, ":"):
			// comment / keep-alive
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		if ctxErr := contextError(ctx); ctxErr != nil {
			return ctxErr
		}
		return classifyTransportError(ctx, err)
	}
	if err := flush(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return contextError(ctx)
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return apperr.New(apperr.Cancelled)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return apperr.New(apperr.Timeout)
	}
	return nil
}

func classifyTransportError(ctx context.Context, err error) error {
	if ctxErr := contextError(ctx); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, context.Canceled) {
		return apperr.New(apperr.Cancelled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return apperr.New(apperr.Timeout)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return apperr.New(apperr.Timeout)
	}
	detail := "network error"
	var dnsErr *net.DNSError
	var opErr *net.OpError
	switch {
	case errors.As(err, &dnsErr):
		detail = "host name could not be resolved"
	case errors.As(err, &opErr) && opErr.Op == "dial":
		detail = "connection refused or host unreachable"
	case strings.Contains(strings.ToLower(err.Error()), "certificate"):
		detail = "TLS certificate error"
	}
	return apperr.Wrap(apperr.ProviderUnreachable, err).WithDetail(detail)
}

func classifyStatus(status int, detail string) error {
	var code apperr.Code
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		code = apperr.ProviderUnauthorized
	case status == http.StatusTooManyRequests:
		code = apperr.ProviderRateLimited
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		code = apperr.Timeout
	case status >= 400 && status < 500:
		code = apperr.ProviderBadRequest
	default:
		code = apperr.ProviderError
	}
	if detail == "" {
		detail = "HTTP " + http.StatusText(status)
	}
	return apperr.New(code).WithDetail(detail)
}

// extractErrorDetail pulls a human readable message out of common provider
// error envelopes and removes anything that looks like the API key.
func extractErrorDetail(body []byte, apiKey string) string {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return ""
	}
	message := ""
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  string          `json:"detail"`
	}
	if json.Unmarshal(body, &envelope) == nil {
		var nested struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		}
		var plain string
		switch {
		case len(envelope.Error) > 0 && json.Unmarshal(envelope.Error, &nested) == nil && nested.Message != "":
			message = nested.Message
		case len(envelope.Error) > 0 && json.Unmarshal(envelope.Error, &plain) == nil && plain != "":
			message = plain
		case envelope.Message != "":
			message = envelope.Message
		case envelope.Detail != "":
			message = envelope.Detail
		}
	} else {
		var list []struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &list) == nil && len(list) > 0 {
			message = list[0].Error.Message
		}
	}
	if message == "" && !bytes.HasPrefix(body, []byte("<")) {
		message = string(body)
	}
	return SanitizeDetail(message, apiKey)
}

// SanitizeDetail collapses whitespace, redacts secrets and truncates text so
// it is safe to show in the UI and logs.
func SanitizeDetail(message, apiKey string) string {
	if apiKey = strings.TrimSpace(apiKey); len(apiKey) >= 6 {
		message = strings.ReplaceAll(message, apiKey, "[redacted]")
	}
	fields := strings.FieldsFunc(message, unicode.IsSpace)
	for i, field := range fields {
		lower := strings.ToLower(field)
		if (strings.HasPrefix(lower, "sk-") || strings.HasPrefix(lower, "bearer")) && len(field) > 12 {
			fields[i] = "[redacted]"
		}
	}
	message = strings.Join(fields, " ")
	runes := []rune(message)
	if len(runes) > maxDetailRunes {
		message = string(runes[:maxDetailRunes]) + "…"
	}
	return message
}

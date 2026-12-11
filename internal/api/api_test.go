package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Pi3-l22/tactly/internal/app"
	"github.com/Pi3-l22/tactly/internal/mockllm"
)

type env struct {
	server *httptest.Server
	client *http.Client
	app    *app.App
	llmURL string
}

func newEnv(t *testing.T, withAuth bool) (env, string) {
	t.Helper()
	llm := httptest.NewServer(&mockllm.Server{})
	t.Cleanup(llm.Close)
	a, err := app.New(app.Config{Mode: app.ModeServer, DataDir: t.TempDir(), Version: "test", SecretKey: "k", HTTPClient: llm.Client()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	opts := Options{App: a, SecurityHeaders: true, Assets: fstest.MapFS{
		"index.html":    {Data: []byte("<html>tactly</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}}
	password := ""
	if withAuth {
		auth, generated, err := NewAuth(context.Background(), a.Store(), "")
		if err != nil || generated == "" {
			t.Fatalf("auth: %v %q", err, generated)
		}
		opts.Auth, password = auth, generated
	}
	server := httptest.NewServer(NewHandler(opts))
	t.Cleanup(server.Close)
	jar, _ := cookiejar.New(nil)
	return env{server: server, client: &http.Client{Jar: jar}, app: a, llmURL: llm.URL + "/v1"}, password
}

func (e env) do(t *testing.T, method, path string, body any, headers ...string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = strings.NewReader(string(data))
	}
	request, _ := http.NewRequest(method, e.server.URL+path, reader)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Tactly", "1")
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := e.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func decodeBody[T any](t *testing.T, response *http.Response) T {
	t.Helper()
	defer response.Body.Close()
	var value T
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return value
}

func TestAuthFlowAndCSRF(t *testing.T) {
	e, password := newEnv(t, true)
	if response := e.do(t, "GET", "/api/bootstrap", nil); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", response.StatusCode)
	}
	meta := decodeBody[map[string]any](t, e.do(t, "GET", "/api/meta", nil))
	if meta["authRequired"] != true || meta["authenticated"] != false {
		t.Fatalf("meta %+v", meta)
	}
	if response := e.do(t, "POST", "/api/auth/login", map[string]string{"password": "wrong-password"}); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password accepted: %d", response.StatusCode)
	}
	if response := e.do(t, "POST", "/api/auth/login", map[string]string{"password": password}); response.StatusCode != http.StatusNoContent {
		t.Fatalf("login failed: %d", response.StatusCode)
	}
	if response := e.do(t, "GET", "/api/bootstrap", nil); response.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap after login: %d", response.StatusCode)
	}
	// State-changing request without the custom header is rejected.
	request, _ := http.NewRequest("PUT", e.server.URL+"/api/profile", strings.NewReader(`{}`))
	response, _ := e.client.Do(request)
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("csrf guard missing: %d", response.StatusCode)
	}
	if response := e.do(t, "POST", "/api/auth/logout", nil); response.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", response.StatusCode)
	}
	if response := e.do(t, "GET", "/api/bootstrap", nil); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session survived logout: %d", response.StatusCode)
	}
}

func TestStaticFallbackAndHeaders(t *testing.T) {
	e, _ := newEnv(t, false)
	response := e.do(t, "GET", "/chat/some-contact", nil)
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != 200 || !strings.Contains(string(body), "tactly") {
		t.Fatalf("SPA fallback failed: %d %s", response.StatusCode, body)
	}
	if response.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("security headers missing")
	}
	if response := e.do(t, "GET", "/assets/missing.js", nil); response.StatusCode != 404 {
		t.Fatalf("missing asset should 404: %d", response.StatusCode)
	}
	if response := e.do(t, "GET", "/assets/app.js", nil); !strings.Contains(response.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("assets should be cached")
	}
}

func TestGenerateOverSSE(t *testing.T) {
	e, _ := newEnv(t, false)
	provider := decodeBody[map[string]any](t, e.do(t, "POST", "/api/providers", map[string]any{
		"preset": "custom", "name": "Mock", "kind": "openai", "baseURL": e.llmURL, "model": "mock-chat", "apiKey": "sk-x",
	}))
	if provider["hasKey"] != true {
		t.Fatalf("provider %+v", provider)
	}
	response := e.do(t, "POST", "/api/generate", map[string]any{"mode": "reply", "text": "今天好累"}, "Accept", "text/event-stream")
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("not an event stream: %s", response.Header.Get("Content-Type"))
	}
	scanner := bufio.NewScanner(response.Body)
	events := map[string]int{}
	var done map[string]any
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			var event map[string]any
			_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event)
			events[event["type"].(string)]++
			if event["type"] == "done" {
				done = event
			}
		}
	}
	if events["input"] != 1 || events["delta"] == 0 || events["done"] != 1 || done == nil {
		t.Fatalf("events %+v", events)
	}
	page := decodeBody[map[string]any](t, e.do(t, "GET", "/api/conversations/_quick/messages", nil))
	if messages := page["messages"].([]any); len(messages) != 2 {
		t.Fatalf("messages %+v", page)
	}
	// Errors use the stable JSON envelope.
	failure := decodeBody[map[string]map[string]any](t, e.do(t, "POST", "/api/contacts", map[string]any{"name": ""}))
	if failure["error"]["code"] != "invalid_input" || failure["error"]["field"] != "name" {
		t.Fatalf("error envelope %+v", failure)
	}
}

func TestResetPasswordAppliesWithoutRestart(t *testing.T) {
	e, password := newEnv(t, true)
	if response := e.do(t, "POST", "/api/auth/login", map[string]string{"password": password}); response.StatusCode != http.StatusNoContent {
		t.Fatalf("login failed: %d", response.StatusCode)
	}
	if err := ResetPassword(context.Background(), e.app.Store(), "brand-new-password"); err != nil {
		t.Fatal(err)
	}
	if response := e.do(t, "POST", "/api/auth/login", map[string]string{"password": password}); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password still accepted: %d", response.StatusCode)
	}
	if response := e.do(t, "POST", "/api/auth/login", map[string]string{"password": "brand-new-password"}); response.StatusCode != http.StatusNoContent {
		t.Fatalf("new password rejected: %d", response.StatusCode)
	}
}

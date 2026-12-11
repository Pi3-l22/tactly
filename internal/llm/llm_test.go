package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

func newTestClient(t *testing.T, kind Kind, handler http.HandlerFunc) Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := New(Config{Kind: kind, BaseURL: server.URL + "/v1", APIKey: "sk-test-secret-key"}, server.Client())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func sampleRequest() Request {
	return Request{Model: "m1", Messages: []Message{
		{Role: RoleSystem, Content: "sys"},
		{Role: RoleAssistant, Content: "earlier"},
		{Role: RoleUser, Content: "hello", Images: []Image{{MIME: "image/png", Data: []byte{1, 2, 3}}}},
	}}
}

func TestOpenAICompleteAndStream(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	client := newTestClient(t, KindOpenAI, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		if gotBody["stream"] == true {
			w.Header().Set("Content-Type", "text/event-stream")
			for _, piece := range []string{"<think>hidden", " plan</think>", "你", "好"} {
				data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": piece}}}})
				fmt.Fprintf(w, "data: %s\n\n", data)
			}
			fmt.Fprint(w, ": keep-alive\n\ndata: [DONE]\n\n")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": "  你好  "}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 2},
		})
	})

	response, err := client.Complete(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if response.Text != "你好" || response.Usage.InputTokens != 10 {
		t.Fatalf("unexpected response %+v", response)
	}
	if gotAuth != "Bearer sk-test-secret-key" {
		t.Fatalf("auth header = %q", gotAuth)
	}
	messages := gotBody["messages"].([]any)
	last := messages[len(messages)-1].(map[string]any)
	parts := last["content"].([]any)
	image := parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Fatalf("image part = %q", image)
	}

	var deltas []string
	streamed, err := client.Stream(context.Background(), sampleRequest(), func(delta string) { deltas = append(deltas, delta) })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if streamed.Text != "你好" || strings.Join(deltas, "") != "你好" {
		t.Fatalf("stream text %q deltas %q", streamed.Text, deltas)
	}
}

func TestOpenAIErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		code   apperr.Code
	}{
		{http.StatusUnauthorized, apperr.ProviderUnauthorized},
		{http.StatusTooManyRequests, apperr.ProviderRateLimited},
		{http.StatusNotFound, apperr.ProviderBadRequest},
		{http.StatusInternalServerError, apperr.ProviderError},
	}
	for _, tc := range cases {
		client := newTestClient(t, KindOpenAI, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key sk-test-secret-key here"}}`))
		})
		_, err := client.Complete(context.Background(), sampleRequest())
		appErr := apperr.As(err)
		if appErr.Code != tc.code {
			t.Fatalf("status %d: code = %s", tc.status, appErr.Code)
		}
		if strings.Contains(appErr.Detail, "sk-test-secret-key") || !strings.Contains(appErr.Detail, "[redacted]") {
			t.Fatalf("detail not redacted: %q", appErr.Detail)
		}
	}
}

func TestStreamCancellation(t *testing.T) {
	client := newTestClient(t, KindOpenAI, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	_, err := client.Stream(ctx, sampleRequest(), nil)
	if !apperr.Is(err, apperr.Cancelled) {
		t.Fatalf("expected cancelled, got %v", err)
	}
}

func TestAnthropicStream(t *testing.T) {
	var body map[string]any
	client := newTestClient(t, KindAnthropic, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "sk-test-secret-key" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("bad request %s %v", r.URL.Path, r.Header)
		}
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7}}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n\n")
		fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":1}}\n\n")
	})
	response, err := client.Stream(context.Background(), sampleRequest(), nil)
	if err != nil || response.Text != "Hi" || response.Usage.InputTokens != 7 || response.FinishReason != "end_turn" {
		t.Fatalf("response %+v err %v", response, err)
	}
	if body["system"] != "sys" {
		t.Fatalf("system = %v", body["system"])
	}
	messages := body["messages"].([]any)
	if first := messages[0].(map[string]any); first["role"] != "user" {
		t.Fatalf("first message must be user, got %v", first["role"])
	}
	if body["max_tokens"].(float64) <= 0 {
		t.Fatalf("max_tokens missing")
	}
}

func TestGeminiCompleteAndModels(t *testing.T) {
	client := newTestClient(t, KindGemini, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "sk-test-secret-key" {
			t.Errorf("missing key header")
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/models/m1:generateContent"):
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"思考","thought":true},{"text":"好的"}]},"finishReason":"STOP"}]}`))
		case strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-x","supportedGenerationMethods":["generateContent"]},{"name":"models/embed","supportedGenerationMethods":["embedContent"]}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	response, err := client.Complete(context.Background(), sampleRequest())
	if err != nil || response.Text != "好的" {
		t.Fatalf("response %+v err %v", response, err)
	}
	models, err := client.ListModels(context.Background())
	if err != nil || len(models) != 1 || models[0].ID != "gemini-x" {
		t.Fatalf("models %+v err %v", models, err)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	valid := map[string]string{
		"https://api.openai.com/v1/":   "https://api.openai.com/v1",
		"http://localhost:11434/v1":    "http://localhost:11434/v1",
		"http://192.168.1.20:8000/v1":  "http://192.168.1.20:8000/v1",
		"http://ollama:11434/v1":       "http://ollama:11434/v1",
		"HTTPS://Example.com/api/v3//": "https://Example.com/api/v3",
	}
	for input, want := range valid {
		got, err := NormalizeBaseURL(input)
		if err != nil || got != want {
			t.Errorf("NormalizeBaseURL(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "ftp://x", "http://api.example.com/v1", "https://u:p@x.com", "https://x.com/v1?key=1"} {
		if _, err := NormalizeBaseURL(input); err == nil {
			t.Errorf("NormalizeBaseURL(%q) accepted", input)
		}
	}
}

func TestStripThinking(t *testing.T) {
	cases := map[string]string{
		"<think>a\nb</think>\n答案":  "答案",
		"答案":                       "答案",
		"<THINK>unterminated":      "",
		"reasoning…</think>final":  "final",
		"前<thinking>x</thinking>后": "前后",
	}
	for input, want := range cases {
		if got := StripThinking(input); got != want {
			t.Errorf("StripThinking(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestThinkFilterStreaming(t *testing.T) {
	var out strings.Builder
	filter := &thinkFilter{emit: func(s string) { out.WriteString(s) }}
	for _, piece := range []string{"<th", "ink>", "secret", "</thi", "nk>\n", "可见", "文字"} {
		filter.write(piece)
	}
	filter.finish()
	if out.String() != "可见文字" {
		t.Fatalf("filtered = %q", out.String())
	}

	out.Reset()
	filter = &thinkFilter{emit: func(s string) { out.WriteString(s) }}
	for _, piece := range []string{"<", "b>粗</b>"} {
		filter.write(piece)
	}
	filter.finish()
	if out.String() != "<b>粗</b>" {
		t.Fatalf("passthrough = %q", out.String())
	}
}

func TestPresetsAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, preset := range Presets() {
		if seen[preset.ID] {
			t.Fatalf("duplicate preset %s", preset.ID)
		}
		seen[preset.ID] = true
		if !preset.Kind.Valid() {
			t.Fatalf("preset %s has invalid kind", preset.ID)
		}
		if preset.BaseURL != "" {
			if _, err := NormalizeBaseURL(preset.BaseURL); err != nil {
				t.Fatalf("preset %s base URL invalid: %v", preset.ID, err)
			}
		}
	}
}

func TestPresetsSerializeEmptyModelListsAsArrays(t *testing.T) {
	data, err := json.Marshal(Presets())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"suggestedModels":null`) {
		t.Fatalf("suggestedModels must never be null: %s", data)
	}
}

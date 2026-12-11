// Package llm is a small, dependency-free client layer for chat models.
//
// Three wire protocols are supported natively:
//
//   - KindOpenAI: the OpenAI Chat Completions protocol, which is also spoken by
//     DeepSeek, Moonshot/Kimi, Qwen (DashScope), Zhipu GLM, Doubao (Ark),
//     SiliconFlow, OpenRouter, Groq, xAI, Mistral, Ollama, LM Studio, vLLM and
//     most other gateways.
//   - KindAnthropic: the Anthropic Messages API.
//   - KindGemini: the Google Gemini generateContent API.
//
// Every client supports plain and streamed completions, image inputs and model
// discovery. Errors are always *apperr.Error values with sanitised details.
package llm

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

// Kind selects the wire protocol.
type Kind string

const (
	KindOpenAI    Kind = "openai"
	KindAnthropic Kind = "anthropic"
	KindGemini    Kind = "gemini"
)

// Valid reports whether k is a supported protocol.
func (k Kind) Valid() bool {
	switch k {
	case KindOpenAI, KindAnthropic, KindGemini:
		return true
	}
	return false
}

// Role is a chat message role.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Image is an inline image attached to a user message.
type Image struct {
	MIME string `json:"mime"`
	Data []byte `json:"-"`
}

// Message is a provider-neutral chat message.
type Message struct {
	Role    Role    `json:"role"`
	Content string  `json:"content"`
	Images  []Image `json:"-"`
}

// Request is a provider-neutral completion request.
type Request struct {
	Model       string
	Messages    []Message
	Temperature *float64
	MaxTokens   int
	// JSON asks the provider for a JSON object when the protocol supports it.
	JSON bool
}

// Usage reports token usage when the provider returns it.
type Usage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

// Response is the final completion result.
type Response struct {
	Text         string `json:"text"`
	FinishReason string `json:"finishReason,omitempty"`
	Usage        Usage  `json:"usage"`
}

// Model is a discovered model identifier.
type Model struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName,omitempty"`
}

// DeltaFunc receives visible text deltas while a response is streamed.
type DeltaFunc func(delta string)

// Client talks to one configured provider endpoint.
type Client interface {
	Complete(ctx context.Context, request Request) (Response, error)
	Stream(ctx context.Context, request Request, onDelta DeltaFunc) (Response, error)
	ListModels(ctx context.Context) ([]Model, error)
}

// Config describes how to reach a provider.
type Config struct {
	Kind    Kind
	BaseURL string
	APIKey  string
	// Headers are extra request headers, e.g. OpenRouter attribution headers.
	Headers map[string]string
	// Timeout bounds a whole completion. Zero means DefaultTimeout.
	Timeout time.Duration
}

// DefaultTimeout bounds a single completion call.
const DefaultTimeout = 120 * time.Second

// maxModelID protects UI and storage from absurd identifiers.
const maxModelID = 200

// New builds a client for cfg. httpClient may be nil.
func New(cfg Config, httpClient *http.Client) (Client, error) {
	if !cfg.Kind.Valid() {
		return nil, apperr.Invalid("kind", "unsupported provider protocol")
	}
	base, err := NormalizeBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	cfg.BaseURL = base
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	t := transport{cfg: cfg, http: httpClient}
	var inner Client
	switch cfg.Kind {
	case KindAnthropic:
		inner = &anthropicClient{t: t}
	case KindGemini:
		inner = &geminiClient{t: t}
	default:
		inner = &openAIClient{t: t}
	}
	return &thinkStripper{inner: inner}, nil
}

func validateRequest(request Request) error {
	model := strings.TrimSpace(request.Model)
	if model == "" || len([]rune(model)) > maxModelID {
		return apperr.Invalid("model", "model id is required")
	}
	if len(request.Messages) == 0 {
		return apperr.Invalid("messages", "at least one message is required")
	}
	return nil
}

// splitSystem separates system messages (joined) from the conversation.
func splitSystem(messages []Message) (string, []Message) {
	var system []string
	rest := make([]Message, 0, len(messages))
	for _, message := range messages {
		if message.Role == RoleSystem {
			if text := strings.TrimSpace(message.Content); text != "" {
				system = append(system, text)
			}
			continue
		}
		rest = append(rest, message)
	}
	return strings.Join(system, "\n\n"), rest
}

// mergeAdjacent merges consecutive messages with the same role. Anthropic and
// Gemini require strictly alternating turns.
func mergeAdjacent(messages []Message) []Message {
	merged := make([]Message, 0, len(messages))
	for _, message := range messages {
		if n := len(merged); n > 0 && merged[n-1].Role == message.Role {
			merged[n-1].Content = strings.TrimSpace(merged[n-1].Content + "\n\n" + message.Content)
			merged[n-1].Images = append(merged[n-1].Images, message.Images...)
			continue
		}
		merged = append(merged, message)
	}
	return merged
}

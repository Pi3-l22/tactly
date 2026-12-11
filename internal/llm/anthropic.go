package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

const (
	anthropicVersion       = "2023-06-01"
	anthropicDefaultTokens = 1024
	modelListTimeout       = 15 * time.Second
)

type anthropicClient struct{ t transport }

type anthropicContent struct {
	Type   string           `json:"type"`
	Text   string           `json:"text,omitempty"`
	Source *anthropicSource `json:"source,omitempty"`
}

type anthropicSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicMessage struct {
	Role    string             `json:"role"`
	Content []anthropicContent `json:"content"`
}

type anthropicRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Stream      bool               `json:"stream,omitempty"`
	Temperature *float64           `json:"temperature,omitempty"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func (c *anthropicClient) path(resource string) string {
	if strings.HasSuffix(c.t.cfg.BaseURL, "/v1") {
		return resource
	}
	return "v1/" + resource
}

func (c *anthropicClient) authorize(request *http.Request) {
	if c.t.cfg.APIKey != "" {
		request.Header.Set("x-api-key", c.t.cfg.APIKey)
	}
	request.Header.Set("anthropic-version", anthropicVersion)
}

func (c *anthropicClient) payload(request Request, stream bool) anthropicRequest {
	system, rest := splitSystem(request.Messages)
	rest = mergeAdjacent(rest)
	if len(rest) > 0 && rest[0].Role != RoleUser {
		rest = append([]Message{{Role: RoleUser, Content: "…"}}, rest...)
	}
	messages := make([]anthropicMessage, 0, len(rest))
	for _, message := range rest {
		content := make([]anthropicContent, 0, len(message.Images)+1)
		for _, image := range message.Images {
			content = append(content, anthropicContent{Type: "image", Source: &anthropicSource{
				Type: "base64", MediaType: image.MIME, Data: base64.StdEncoding.EncodeToString(image.Data),
			}})
		}
		if text := message.Content; strings.TrimSpace(text) != "" || len(content) == 0 {
			if strings.TrimSpace(text) == "" {
				text = "…"
			}
			content = append(content, anthropicContent{Type: "text", Text: text})
		}
		messages = append(messages, anthropicMessage{Role: string(message.Role), Content: content})
	}
	maxTokens := request.MaxTokens
	if maxTokens <= 0 {
		maxTokens = anthropicDefaultTokens
	}
	if request.JSON {
		system = strings.TrimSpace(system + "\n\nRespond with a single JSON object and nothing else.")
	}
	return anthropicRequest{
		Model: strings.TrimSpace(request.Model), MaxTokens: maxTokens, System: system,
		Messages: messages, Stream: stream, Temperature: request.Temperature,
	}
}

func (c *anthropicClient) Complete(ctx context.Context, request Request) (Response, error) {
	if err := validateRequest(request); err != nil {
		return Response{}, err
	}
	callCtx, cancel := c.t.withTimeout(ctx)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodPost, c.path("messages"), c.payload(request, false))
	if err != nil {
		return Response{}, err
	}
	c.authorize(httpRequest)
	var payload struct {
		Content    []anthropicContent `json:"content"`
		StopReason string             `json:"stop_reason"`
		Usage      anthropicUsage     `json:"usage"`
	}
	if err := c.t.doJSON(callCtx, httpRequest, &payload); err != nil {
		return Response{}, err
	}
	var builder strings.Builder
	for _, block := range payload.Content {
		if block.Type == "text" {
			builder.WriteString(block.Text)
		}
	}
	result := Response{
		Text: builder.String(), FinishReason: payload.StopReason,
		Usage: Usage{InputTokens: payload.Usage.InputTokens, OutputTokens: payload.Usage.OutputTokens},
	}
	if strings.TrimSpace(result.Text) == "" {
		return result, apperr.New(apperr.ProviderEmptyOutput)
	}
	return result, nil
}

func (c *anthropicClient) Stream(ctx context.Context, request Request, onDelta DeltaFunc) (Response, error) {
	if err := validateRequest(request); err != nil {
		return Response{}, err
	}
	callCtx, cancel := c.t.withTimeout(ctx)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodPost, c.path("messages"), c.payload(request, true))
	if err != nil {
		return Response{}, err
	}
	c.authorize(httpRequest)
	httpRequest.Header.Set("Accept", "text/event-stream")
	response, err := c.t.do(callCtx, httpRequest)
	if err != nil {
		return Response{}, err
	}
	defer response.Body.Close()

	var builder strings.Builder
	result := Response{}
	err = readSSE(callCtx, response.Body, func(_ string, data []byte) error {
		var event struct {
			Type  string `json:"type"`
			Delta struct {
				Type       string `json:"type"`
				Text       string `json:"text"`
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			Message struct {
				Usage anthropicUsage `json:"usage"`
			} `json:"message"`
			Usage *anthropicUsage `json:"usage"`
			Error *struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &event) != nil {
			return nil
		}
		switch event.Type {
		case "message_start":
			result.Usage.InputTokens = event.Message.Usage.InputTokens
		case "content_block_delta":
			if event.Delta.Type == "text_delta" && event.Delta.Text != "" {
				builder.WriteString(event.Delta.Text)
				if onDelta != nil {
					onDelta(event.Delta.Text)
				}
			}
		case "message_delta":
			if event.Delta.StopReason != "" {
				result.FinishReason = event.Delta.StopReason
			}
			if event.Usage != nil {
				result.Usage.OutputTokens = event.Usage.OutputTokens
			}
		case "error":
			detail := "stream error"
			code := apperr.ProviderError
			if event.Error != nil {
				detail = SanitizeDetail(event.Error.Message, c.t.cfg.APIKey)
				if event.Error.Type == "overloaded_error" || event.Error.Type == "rate_limit_error" {
					code = apperr.ProviderRateLimited
				}
			}
			return apperr.New(code).WithDetail(detail)
		}
		return nil
	})
	result.Text = builder.String()
	if err != nil {
		return result, err
	}
	if strings.TrimSpace(result.Text) == "" {
		return result, apperr.New(apperr.ProviderEmptyOutput)
	}
	return result, nil
}

func (c *anthropicClient) ListModels(ctx context.Context) ([]Model, error) {
	callCtx, cancel := context.WithTimeout(orBackground(ctx), modelListTimeout)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodGet, c.path("models?limit=1000"), nil)
	if err != nil {
		return nil, err
	}
	c.authorize(httpRequest)
	var payload struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if err := c.t.doJSON(callCtx, httpRequest, &payload); err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(payload.Data))
	for _, item := range payload.Data {
		models = append(models, Model{ID: item.ID, DisplayName: item.DisplayName})
	}
	return dedupeModels(models), nil
}

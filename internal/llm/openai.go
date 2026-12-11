package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

type openAIClient struct{ t transport }

type openAIMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type openAIPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openAIImageURL `json:"image_url,omitempty"`
}

type openAIImageURL struct {
	URL string `json:"url"`
}

type openAIRequest struct {
	Model          string          `json:"model"`
	Messages       []openAIMessage `json:"messages"`
	Stream         bool            `json:"stream"`
	Temperature    *float64        `json:"temperature,omitempty"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	ResponseFormat *struct {
		Type string `json:"type"`
	} `json:"response_format,omitempty"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
		Delta struct {
			Content any `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *openAIClient) payload(request Request, stream bool) openAIRequest {
	messages := make([]openAIMessage, 0, len(request.Messages))
	for _, message := range request.Messages {
		if len(message.Images) == 0 {
			messages = append(messages, openAIMessage{Role: string(message.Role), Content: message.Content})
			continue
		}
		parts := make([]openAIPart, 0, len(message.Images)+1)
		if strings.TrimSpace(message.Content) != "" {
			parts = append(parts, openAIPart{Type: "text", Text: message.Content})
		}
		for _, image := range message.Images {
			url := "data:" + image.MIME + ";base64," + base64.StdEncoding.EncodeToString(image.Data)
			parts = append(parts, openAIPart{Type: "image_url", ImageURL: &openAIImageURL{URL: url}})
		}
		messages = append(messages, openAIMessage{Role: string(message.Role), Content: parts})
	}
	payload := openAIRequest{
		Model:       strings.TrimSpace(request.Model),
		Messages:    messages,
		Stream:      stream,
		Temperature: request.Temperature,
		MaxTokens:   request.MaxTokens,
	}
	if request.JSON {
		payload.ResponseFormat = &struct {
			Type string `json:"type"`
		}{Type: "json_object"}
	}
	return payload
}

func (c *openAIClient) authorize(request *http.Request) {
	if c.t.cfg.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.t.cfg.APIKey)
	}
}

func (c *openAIClient) Complete(ctx context.Context, request Request) (Response, error) {
	if err := validateRequest(request); err != nil {
		return Response{}, err
	}
	callCtx, cancel := c.t.withTimeout(ctx)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodPost, "chat/completions", c.payload(request, false))
	if err != nil {
		return Response{}, err
	}
	c.authorize(httpRequest)
	var payload openAIResponse
	if err := c.t.doJSON(callCtx, httpRequest, &payload); err != nil {
		return Response{}, err
	}
	if payload.Error != nil && payload.Error.Message != "" {
		return Response{}, apperr.New(apperr.ProviderError).WithDetail(SanitizeDetail(payload.Error.Message, c.t.cfg.APIKey))
	}
	if len(payload.Choices) == 0 {
		return Response{}, apperr.New(apperr.ProviderEmptyOutput)
	}
	result := Response{
		Text:         openAIContentText(payload.Choices[0].Message.Content),
		FinishReason: payload.Choices[0].FinishReason,
	}
	if payload.Usage != nil {
		result.Usage = Usage{InputTokens: payload.Usage.PromptTokens, OutputTokens: payload.Usage.CompletionTokens}
	}
	if strings.TrimSpace(result.Text) == "" {
		return result, apperr.New(apperr.ProviderEmptyOutput)
	}
	return result, nil
}

func (c *openAIClient) Stream(ctx context.Context, request Request, onDelta DeltaFunc) (Response, error) {
	if err := validateRequest(request); err != nil {
		return Response{}, err
	}
	callCtx, cancel := c.t.withTimeout(ctx)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodPost, "chat/completions", c.payload(request, true))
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

	// Some gateways ignore stream=true and answer with a single JSON body.
	if !strings.Contains(response.Header.Get("Content-Type"), "event-stream") {
		var payload openAIResponse
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil || len(payload.Choices) == 0 {
			return Response{}, apperr.New(apperr.ProviderEmptyOutput)
		}
		text := openAIContentText(payload.Choices[0].Message.Content)
		if text != "" && onDelta != nil {
			onDelta(text)
		}
		if strings.TrimSpace(text) == "" {
			return Response{}, apperr.New(apperr.ProviderEmptyOutput)
		}
		return Response{Text: text, FinishReason: payload.Choices[0].FinishReason}, nil
	}

	var builder strings.Builder
	result := Response{}
	err = readSSE(callCtx, response.Body, func(_ string, data []byte) error {
		var chunk openAIResponse
		if json.Unmarshal(data, &chunk) != nil {
			return nil
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return apperr.New(apperr.ProviderError).WithDetail(SanitizeDetail(chunk.Error.Message, c.t.cfg.APIKey))
		}
		if chunk.Usage != nil {
			result.Usage = Usage{InputTokens: chunk.Usage.PromptTokens, OutputTokens: chunk.Usage.CompletionTokens}
		}
		for _, choice := range chunk.Choices {
			if delta := openAIContentText(choice.Delta.Content); delta != "" {
				builder.WriteString(delta)
				if onDelta != nil {
					onDelta(delta)
				}
			}
			if choice.FinishReason != "" {
				result.FinishReason = choice.FinishReason
			}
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

// openAIContentText accepts both string content and the array-of-parts form
// some compatible servers return.
func openAIContentText(content any) string {
	switch value := content.(type) {
	case string:
		return value
	case []any:
		var builder strings.Builder
		for _, item := range value {
			if part, ok := item.(map[string]any); ok {
				if text, ok := part["text"].(string); ok {
					builder.WriteString(text)
				}
			}
		}
		return builder.String()
	}
	return ""
}

func (c *openAIClient) ListModels(ctx context.Context) ([]Model, error) {
	callCtx, cancel := context.WithTimeout(orBackground(ctx), modelListTimeout)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodGet, "models", nil)
	if err != nil {
		return nil, err
	}
	c.authorize(httpRequest)
	var payload struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
		// Ollama native shape, returned by some proxies.
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := c.t.doJSON(callCtx, httpRequest, &payload); err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(payload.Data)+len(payload.Models))
	for _, item := range payload.Data {
		models = append(models, Model{ID: item.ID, DisplayName: item.Name})
	}
	for _, item := range payload.Models {
		id := item.Model
		if id == "" {
			id = item.Name
		}
		models = append(models, Model{ID: id})
	}
	return dedupeModels(models), nil
}

func dedupeModels(models []Model) []Model {
	seen := make(map[string]struct{}, len(models))
	result := make([]Model, 0, len(models))
	for _, model := range models {
		model.ID = strings.TrimSpace(model.ID)
		if model.ID == "" || len([]rune(model.ID)) > maxModelID {
			continue
		}
		if _, ok := seen[model.ID]; ok {
			continue
		}
		seen[model.ID] = struct{}{}
		if model.DisplayName == model.ID {
			model.DisplayName = ""
		}
		result = append(result, model)
	}
	sort.SliceStable(result, func(i, j int) bool { return strings.ToLower(result[i].ID) < strings.ToLower(result[j].ID) })
	return result
}

func orBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

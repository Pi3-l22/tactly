package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/Pi3-l22/tactly/internal/apperr"
)

type geminiClient struct{ t transport }

type geminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *geminiInlineData `json:"inline_data,omitempty"`
	Thought    bool              `json:"thought,omitempty"`
}

type geminiInlineData struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiGenerationConfig struct {
	Temperature      *float64 `json:"temperature,omitempty"`
	MaxOutputTokens  int      `json:"maxOutputTokens,omitempty"`
	ResponseMimeType string   `json:"responseMimeType,omitempty"`
}

type geminiRequest struct {
	SystemInstruction *geminiContent          `json:"systemInstruction,omitempty"`
	Contents          []geminiContent         `json:"contents"`
	GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *geminiClient) modelPath(model string) string {
	model = strings.TrimSpace(model)
	if !strings.HasPrefix(model, "models/") && !strings.HasPrefix(model, "tunedModels/") {
		model = "models/" + model
	}
	return model
}

func (c *geminiClient) authorize(request *http.Request) {
	if c.t.cfg.APIKey != "" {
		request.Header.Set("x-goog-api-key", c.t.cfg.APIKey)
	}
}

func (c *geminiClient) payload(request Request) geminiRequest {
	system, rest := splitSystem(request.Messages)
	rest = mergeAdjacent(rest)
	if len(rest) > 0 && rest[0].Role != RoleUser {
		rest = append([]Message{{Role: RoleUser, Content: "…"}}, rest...)
	}
	contents := make([]geminiContent, 0, len(rest))
	for _, message := range rest {
		role := "user"
		if message.Role == RoleAssistant {
			role = "model"
		}
		parts := make([]geminiPart, 0, len(message.Images)+1)
		for _, image := range message.Images {
			parts = append(parts, geminiPart{InlineData: &geminiInlineData{MimeType: image.MIME, Data: base64.StdEncoding.EncodeToString(image.Data)}})
		}
		if strings.TrimSpace(message.Content) != "" || len(parts) == 0 {
			text := message.Content
			if strings.TrimSpace(text) == "" {
				text = "…"
			}
			parts = append(parts, geminiPart{Text: text})
		}
		contents = append(contents, geminiContent{Role: role, Parts: parts})
	}
	payload := geminiRequest{Contents: contents}
	if system != "" {
		payload.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: system}}}
	}
	if request.Temperature != nil || request.MaxTokens > 0 || request.JSON {
		payload.GenerationConfig = &geminiGenerationConfig{Temperature: request.Temperature, MaxOutputTokens: request.MaxTokens}
		if request.JSON {
			payload.GenerationConfig.ResponseMimeType = "application/json"
		}
	}
	return payload
}

func geminiText(response geminiResponse) (string, string) {
	if len(response.Candidates) == 0 {
		return "", ""
	}
	var builder strings.Builder
	for _, part := range response.Candidates[0].Content.Parts {
		if !part.Thought {
			builder.WriteString(part.Text)
		}
	}
	return builder.String(), response.Candidates[0].FinishReason
}

func (c *geminiClient) checkBlocked(response geminiResponse) error {
	if response.Error != nil && response.Error.Message != "" {
		return apperr.New(apperr.ProviderError).WithDetail(SanitizeDetail(response.Error.Message, c.t.cfg.APIKey))
	}
	if response.PromptFeedback != nil && response.PromptFeedback.BlockReason != "" {
		return apperr.New(apperr.ProviderBadRequest).WithDetail("blocked by provider safety filter: " + response.PromptFeedback.BlockReason)
	}
	return nil
}

func (c *geminiClient) Complete(ctx context.Context, request Request) (Response, error) {
	if err := validateRequest(request); err != nil {
		return Response{}, err
	}
	callCtx, cancel := c.t.withTimeout(ctx)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodPost, c.modelPath(request.Model)+":generateContent", c.payload(request))
	if err != nil {
		return Response{}, err
	}
	c.authorize(httpRequest)
	var payload geminiResponse
	if err := c.t.doJSON(callCtx, httpRequest, &payload); err != nil {
		return Response{}, err
	}
	if err := c.checkBlocked(payload); err != nil {
		return Response{}, err
	}
	text, finish := geminiText(payload)
	result := Response{Text: text, FinishReason: finish, Usage: Usage{
		InputTokens: payload.UsageMetadata.PromptTokenCount, OutputTokens: payload.UsageMetadata.CandidatesTokenCount,
	}}
	if strings.TrimSpace(text) == "" {
		return result, apperr.New(apperr.ProviderEmptyOutput)
	}
	return result, nil
}

func (c *geminiClient) Stream(ctx context.Context, request Request, onDelta DeltaFunc) (Response, error) {
	if err := validateRequest(request); err != nil {
		return Response{}, err
	}
	callCtx, cancel := c.t.withTimeout(ctx)
	defer cancel()
	httpRequest, err := c.t.newRequest(callCtx, http.MethodPost, c.modelPath(request.Model)+":streamGenerateContent?alt=sse", c.payload(request))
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
		var chunk geminiResponse
		if json.Unmarshal(data, &chunk) != nil {
			return nil
		}
		if err := c.checkBlocked(chunk); err != nil {
			return err
		}
		text, finish := geminiText(chunk)
		if text != "" {
			builder.WriteString(text)
			if onDelta != nil {
				onDelta(text)
			}
		}
		if finish != "" {
			result.FinishReason = finish
		}
		if chunk.UsageMetadata.PromptTokenCount > 0 {
			result.Usage = Usage{InputTokens: chunk.UsageMetadata.PromptTokenCount, OutputTokens: chunk.UsageMetadata.CandidatesTokenCount}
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

func (c *geminiClient) ListModels(ctx context.Context) ([]Model, error) {
	callCtx, cancel := context.WithTimeout(orBackground(ctx), modelListTimeout)
	defer cancel()
	models := make([]Model, 0, 64)
	pageToken := ""
	for page := 0; page < 10; page++ {
		path := "models?pageSize=1000"
		if pageToken != "" {
			path += "&pageToken=" + url.QueryEscape(pageToken)
		}
		httpRequest, err := c.t.newRequest(callCtx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		c.authorize(httpRequest)
		var payload struct {
			Models []struct {
				Name                       string   `json:"name"`
				DisplayName                string   `json:"displayName"`
				SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := c.t.doJSON(callCtx, httpRequest, &payload); err != nil {
			return nil, err
		}
		for _, item := range payload.Models {
			supported := len(item.SupportedGenerationMethods) == 0
			for _, method := range item.SupportedGenerationMethods {
				if method == "generateContent" {
					supported = true
				}
			}
			if supported {
				models = append(models, Model{ID: strings.TrimPrefix(item.Name, "models/"), DisplayName: item.DisplayName})
			}
		}
		if payload.NextPageToken == "" {
			break
		}
		pageToken = payload.NextPageToken
	}
	return dedupeModels(models), nil
}

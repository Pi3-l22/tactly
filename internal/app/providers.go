package app

import (
	"context"
	"strings"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/llm"
	"github.com/Pi3-l22/tactly/internal/prompt"
)

// ProviderInput creates or updates a provider. APIKey nil keeps the stored key.
type ProviderInput struct {
	domain.Provider
	APIKey *string `json:"apiKey,omitempty"`
}

// ProviderProbe identifies a provider for discovery or testing: either a saved
// provider (ID), a draft that is not saved yet, or both (draft overrides).
type ProviderProbe struct {
	ProviderID string           `json:"providerID"`
	Draft      *domain.Provider `json:"draft,omitempty"`
	APIKey     string           `json:"apiKey,omitempty"`
	Model      string           `json:"model,omitempty"`
}

// TestResult reports a connection test.
type TestResult struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	Reply     string `json:"reply,omitempty"`
	Model     string `json:"model"`
}

func normalizeProvider(p domain.Provider) (domain.Provider, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Model = strings.TrimSpace(p.Model)
	p.Preset = strings.TrimSpace(p.Preset)
	if p.Preset != "" {
		if preset, ok := llm.PresetByID(p.Preset); ok {
			if p.Kind == "" {
				p.Kind = string(preset.Kind)
			}
			if strings.TrimSpace(p.BaseURL) == "" {
				p.BaseURL = preset.BaseURL
			}
			if p.Name == "" {
				p.Name = preset.Name
			}
		}
	}
	if p.Name == "" {
		return p, apperr.Invalid("name", "name is required")
	}
	if err := domain.CheckRunes("name", p.Name, 60); err != nil {
		return p, err
	}
	if err := domain.CheckRunes("model", p.Model, 200); err != nil {
		return p, err
	}
	if !llm.Kind(p.Kind).Valid() {
		return p, apperr.Invalid("kind", "unsupported provider protocol")
	}
	base, err := llm.NormalizeBaseURL(p.BaseURL)
	if err != nil {
		return p, err
	}
	p.BaseURL = base
	if p.Temperature != nil && (*p.Temperature < 0 || *p.Temperature > 2) {
		return p, apperr.Invalid("temperature", "temperature must be between 0 and 2")
	}
	if p.MaxTokens < 0 || p.MaxTokens > 64000 {
		return p, apperr.Invalid("maxTokens", "max tokens is out of range")
	}
	cleaned := map[string]string{}
	for key, value := range p.Headers {
		key = strings.TrimSpace(key)
		lower := strings.ToLower(key)
		if key == "" || lower == "authorization" || lower == "x-api-key" || lower == "x-goog-api-key" || len(cleaned) >= 10 {
			continue
		}
		cleaned[key] = strings.TrimSpace(value)
	}
	p.Headers = cleaned
	if len(p.Headers) == 0 {
		p.Headers = nil
	}
	return p, nil
}

// Providers lists configured providers.
func (a *App) Providers(ctx context.Context) ([]domain.Provider, error) {
	return a.store.Providers(ctx)
}

// SaveProvider creates or updates a provider. The first provider becomes the
// active one automatically.
func (a *App) SaveProvider(ctx context.Context, input ProviderInput) (domain.Provider, error) {
	p, err := normalizeProvider(input.Provider)
	if err != nil {
		return p, err
	}
	if input.APIKey != nil {
		key := strings.TrimSpace(*input.APIKey)
		if len(key) > 4096 {
			return p, apperr.Invalid("apiKey", "API key is too long")
		}
		input.APIKey = &key
		if key == "" && p.ID != "" {
			// An empty key on update means "keep"; use DeleteProviderKey to clear.
			input.APIKey = nil
		}
	}
	saved, err := a.store.SaveProvider(ctx, p, input.APIKey)
	if err != nil {
		return saved, err
	}
	settings, err := a.store.Settings(ctx)
	if err == nil && settings.ActiveProviderID == "" {
		settings.ActiveProviderID = saved.ID
		_ = a.store.SaveSettings(ctx, settings)
	}
	return saved, nil
}

// DeleteProvider removes a provider and repoints settings.
func (a *App) DeleteProvider(ctx context.Context, providerID string) error {
	if err := a.store.DeleteProvider(ctx, providerID); err != nil {
		return err
	}
	settings, err := a.store.Settings(ctx)
	if err != nil {
		return nil
	}
	changed := false
	if settings.ActiveProviderID == providerID {
		settings.ActiveProviderID = ""
		if providers, err := a.store.Providers(ctx); err == nil && len(providers) > 0 {
			settings.ActiveProviderID = providers[0].ID
		}
		changed = true
	}
	if settings.VisionProviderID == providerID {
		settings.VisionProviderID, settings.VisionModel = "", ""
		changed = true
	}
	if changed {
		_ = a.store.SaveSettings(ctx, settings)
	}
	return nil
}

// resolved is a ready-to-use client.
type resolved struct {
	provider domain.Provider
	client   llm.Client
	model    string
}

func (a *App) clientFor(p domain.Provider, key string) (llm.Client, error) {
	if preset, ok := llm.PresetByID(p.Preset); ok && preset.RequiresKey && strings.TrimSpace(key) == "" {
		return nil, apperr.New(apperr.ProviderKeyMissing)
	}
	return llm.New(llm.Config{Kind: llm.Kind(p.Kind), BaseURL: p.BaseURL, APIKey: key, Headers: p.Headers}, a.http)
}

// resolveProvider picks a provider by ID, falling back to the active one.
func (a *App) resolveProvider(ctx context.Context, providerID, model string) (resolved, error) {
	if providerID == "" {
		settings, err := a.store.Settings(ctx)
		if err != nil {
			return resolved{}, err
		}
		providerID = settings.ActiveProviderID
	}
	if providerID == "" {
		providers, err := a.store.Providers(ctx)
		if err != nil {
			return resolved{}, err
		}
		if len(providers) == 0 {
			return resolved{}, apperr.New(apperr.ProviderNotConfigured)
		}
		providerID = providers[0].ID
	}
	p, key, err := a.store.Provider(ctx, providerID)
	if apperr.Is(err, apperr.NotFound) {
		return resolved{}, apperr.New(apperr.ProviderNotConfigured)
	}
	if err != nil {
		return resolved{}, err
	}
	client, err := a.clientFor(p, key)
	if err != nil {
		return resolved{}, err
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = p.Model
	}
	if model == "" {
		return resolved{}, apperr.Invalid("model", "select a model for this provider first")
	}
	return resolved{provider: p, client: client, model: model}, nil
}

func (a *App) probeClient(ctx context.Context, probe ProviderProbe) (domain.Provider, llm.Client, error) {
	var p domain.Provider
	key := strings.TrimSpace(probe.APIKey)
	if probe.ProviderID != "" {
		stored, storedKey, err := a.store.Provider(ctx, probe.ProviderID)
		if err != nil {
			return p, nil, err
		}
		p = stored
		if key == "" {
			key = storedKey
		}
	}
	if probe.Draft != nil {
		draft := *probe.Draft
		if draft.Name == "" {
			draft.Name = "draft"
		}
		normalized, err := normalizeProvider(draft)
		if err != nil {
			return p, nil, err
		}
		p.Kind, p.BaseURL, p.Preset, p.Headers, p.Model = normalized.Kind, normalized.BaseURL, normalized.Preset, normalized.Headers, normalized.Model
		p.Temperature, p.MaxTokens = normalized.Temperature, normalized.MaxTokens
	}
	if p.Kind == "" {
		return p, nil, apperr.Invalid("providerID", "provider is required")
	}
	client, err := a.clientFor(p, key)
	return p, client, err
}

// ListModels discovers the models offered by a provider.
func (a *App) ListModels(ctx context.Context, probe ProviderProbe) ([]llm.Model, error) {
	_, client, err := a.probeClient(ctx, probe)
	if err != nil {
		return nil, err
	}
	return client.ListModels(ctx)
}

// TestProvider sends a tiny completion to verify credentials and model.
func (a *App) TestProvider(ctx context.Context, probe ProviderProbe) (TestResult, error) {
	p, client, err := a.probeClient(ctx, probe)
	if err != nil {
		return TestResult{}, err
	}
	model := strings.TrimSpace(probe.Model)
	if model == "" {
		model = p.Model
	}
	if model == "" {
		return TestResult{}, apperr.Invalid("model", "model is required")
	}
	started := time.Now()
	callCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	response, err := client.Complete(callCtx, llm.Request{
		Model: model, MaxTokens: 512, Temperature: p.Temperature,
		Messages: []llm.Message{{Role: llm.RoleSystem, Content: "Reply with the single word OK."}, {Role: llm.RoleUser, Content: "ping"}},
	})
	if err != nil {
		return TestResult{Model: model}, err
	}
	return TestResult{OK: true, LatencyMs: time.Since(started).Milliseconds(), Reply: domain.TrimRunes(strings.TrimSpace(response.Text), 60), Model: model}, nil
}

func requestFor(r resolved, messages []llm.Message) llm.Request {
	return llm.Request{Model: r.model, Messages: messages, Temperature: r.provider.Temperature, MaxTokens: r.provider.MaxTokens}
}

// completeJSON asks for JSON and retries without response_format when a
// gateway rejects that parameter.
func (a *App) completeJSON(ctx context.Context, r resolved, messages []llm.Message, maxTokens int) (llm.Response, error) {
	request := requestFor(r, messages)
	request.JSON = true
	if request.MaxTokens == 0 && maxTokens > 0 {
		request.MaxTokens = maxTokens
	}
	response, err := r.client.Complete(ctx, request)
	if apperr.Is(err, apperr.ProviderBadRequest) {
		request.JSON = false
		response, err = r.client.Complete(ctx, request)
	}
	return response, err
}

// completeJSONWithActive is used by voice learning.
func (a *App) completeJSONWithActive(ctx context.Context, messages []llm.Message) (string, error) {
	r, err := a.resolveProvider(ctx, "", "")
	if err != nil {
		return "", err
	}
	response, err := a.completeJSON(ctx, r, messages, 2048)
	return response.Text, err
}

// Screenshot import ---------------------------------------------------------------

// ImageInput is an uploaded image.
type ImageInput struct {
	MIME string `json:"mime"`
	Data []byte `json:"data"`
}

// ExtractedMessage is one recognised chat line.
type ExtractedMessage struct {
	Role domain.Role `json:"role"`
	Text string      `json:"text"`
}

// Extraction is the screenshot recognition result.
type Extraction struct {
	ContactName string             `json:"contactName"`
	Messages    []ExtractedMessage `json:"messages"`
	Model       string             `json:"model"`
}

// ExtractScreenshot transcribes chat screenshots with a vision model.
func (a *App) ExtractScreenshot(ctx context.Context, images []ImageInput) (Extraction, error) {
	if len(images) == 0 || len(images) > 6 {
		return Extraction{}, apperr.Invalid("images", "attach 1 to 6 screenshots")
	}
	llmImages := make([]llm.Image, 0, len(images))
	for _, image := range images {
		mime := strings.ToLower(strings.TrimSpace(image.MIME))
		switch mime {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
		default:
			return Extraction{}, apperr.Invalid("images", "only PNG, JPEG, WebP and GIF images are supported")
		}
		if len(image.Data) == 0 || len(image.Data) > domain.MaxImportImageBytes {
			return Extraction{}, apperr.Invalid("images", "each image must be smaller than 8 MB")
		}
		llmImages = append(llmImages, llm.Image{MIME: mime, Data: image.Data})
	}
	settings, err := a.store.Settings(ctx)
	if err != nil {
		return Extraction{}, err
	}
	r, err := a.resolveProvider(ctx, settings.VisionProviderID, settings.VisionModel)
	if err != nil {
		return Extraction{}, err
	}
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	response, err := a.completeJSON(callCtx, r, prompt.BuildVisionExtract(llmImages), 4096)
	if err != nil {
		if apperr.Is(err, apperr.ProviderBadRequest) {
			return Extraction{}, apperr.New(apperr.VisionUnsupported).WithDetail(apperr.As(err).Detail)
		}
		return Extraction{}, err
	}
	parsed, err := prompt.ParseExtractedDialogue(response.Text)
	if err != nil {
		return Extraction{}, err
	}
	result := Extraction{ContactName: parsed.ContactName, Model: r.model, Messages: make([]ExtractedMessage, 0, len(parsed.Messages))}
	for _, message := range parsed.Messages {
		role := domain.RoleThem
		if message.Speaker == "me" {
			role = domain.RoleMe
		}
		result.Messages = append(result.Messages, ExtractedMessage{Role: role, Text: message.Text})
	}
	return result, nil
}

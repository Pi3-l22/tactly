package llm

// Preset describes a well-known provider so users only need to paste a key.
// Suggested models are examples; the UI always offers live model discovery.
type Preset struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Kind            Kind     `json:"kind"`
	BaseURL         string   `json:"baseURL"`
	Region          string   `json:"region"` // global, cn or local
	RequiresKey     bool     `json:"requiresKey"`
	KeyURL          string   `json:"keyURL,omitempty"`
	DocsURL         string   `json:"docsURL,omitempty"`
	SuggestedModels []string `json:"suggestedModels"`
}

// Presets returns the built-in provider catalogue in display order.
func Presets() []Preset {
	presets := make([]Preset, len(presetCatalogue))
	for i, preset := range presetCatalogue {
		preset.SuggestedModels = append([]string{}, preset.SuggestedModels...)
		presets[i] = preset
	}
	return presets
}

// PresetByID returns a preset and whether it exists.
func PresetByID(id string) (Preset, bool) {
	for _, preset := range presetCatalogue {
		if preset.ID == id {
			return preset, true
		}
	}
	return Preset{}, false
}

var presetCatalogue = []Preset{
	{
		ID: "openai", Name: "OpenAI", Kind: KindOpenAI, BaseURL: "https://api.openai.com/v1", Region: "global", RequiresKey: true,
		KeyURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs",
		SuggestedModels: []string{"gpt-5-mini", "gpt-5", "gpt-4.1-mini"},
	},
	{
		ID: "anthropic", Name: "Anthropic Claude", Kind: KindAnthropic, BaseURL: "https://api.anthropic.com", Region: "global", RequiresKey: true,
		KeyURL: "https://console.anthropic.com/settings/keys", DocsURL: "https://docs.anthropic.com",
		SuggestedModels: []string{"claude-sonnet-5-5", "claude-haiku-5-5", "claude-opus-5-5"},
	},
	{
		ID: "gemini", Name: "Google Gemini", Kind: KindGemini, BaseURL: "https://generativelanguage.googleapis.com/v1beta", Region: "global", RequiresKey: true,
		KeyURL: "https://aistudio.google.com/apikey", DocsURL: "https://ai.google.dev/gemini-api/docs",
		SuggestedModels: []string{"gemini-2.5-flash", "gemini-2.5-pro"},
	},
	{
		ID: "deepseek", Name: "DeepSeek", Kind: KindOpenAI, BaseURL: "https://api.deepseek.com", Region: "cn", RequiresKey: true,
		KeyURL: "https://platform.deepseek.com/api_keys", DocsURL: "https://api-docs.deepseek.com",
		SuggestedModels: []string{"deepseek-chat", "deepseek-reasoner"},
	},
	{
		ID: "moonshot", Name: "Moonshot Kimi", Kind: KindOpenAI, BaseURL: "https://api.moonshot.cn/v1", Region: "cn", RequiresKey: true,
		KeyURL: "https://platform.moonshot.cn/console/api-keys", DocsURL: "https://platform.moonshot.cn/docs",
		SuggestedModels: []string{"kimi-k2-turbo-preview", "moonshot-v1-8k"},
	},
	{
		ID: "qwen", Name: "阿里云百炼 Qwen", Kind: KindOpenAI, BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Region: "cn", RequiresKey: true,
		KeyURL: "https://bailian.console.aliyun.com/?apiKey=1", DocsURL: "https://help.aliyun.com/zh/model-studio/",
		SuggestedModels: []string{"qwen-plus", "qwen-max", "qwen-turbo", "qwen-vl-plus"},
	},
	{
		ID: "zhipu", Name: "智谱 GLM", Kind: KindOpenAI, BaseURL: "https://open.bigmodel.cn/api/paas/v4", Region: "cn", RequiresKey: true,
		KeyURL: "https://open.bigmodel.cn/usercenter/apikeys", DocsURL: "https://docs.bigmodel.cn",
		SuggestedModels: []string{"glm-4.5", "glm-4-flash", "glm-4v-flash"},
	},
	{
		ID: "doubao", Name: "火山方舟 豆包", Kind: KindOpenAI, BaseURL: "https://ark.cn-beijing.volces.com/api/v3", Region: "cn", RequiresKey: true,
		KeyURL: "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey", DocsURL: "https://www.volcengine.com/docs/82379",
		SuggestedModels: []string{"doubao-seed-1-6-250615", "doubao-1-5-pro-32k-250115"},
	},
	{
		ID: "siliconflow", Name: "硅基流动 SiliconFlow", Kind: KindOpenAI, BaseURL: "https://api.siliconflow.cn/v1", Region: "cn", RequiresKey: true,
		KeyURL: "https://cloud.siliconflow.cn/account/ak", DocsURL: "https://docs.siliconflow.cn",
		SuggestedModels: []string{"deepseek-ai/DeepSeek-V3", "Qwen/Qwen3-32B"},
	},
	{
		ID: "openrouter", Name: "OpenRouter", Kind: KindOpenAI, BaseURL: "https://openrouter.ai/api/v1", Region: "global", RequiresKey: true,
		KeyURL: "https://openrouter.ai/keys", DocsURL: "https://openrouter.ai/docs",
		SuggestedModels: []string{"openai/gpt-5-mini", "anthropic/claude-sonnet-5-5", "google/gemini-2.5-flash"},
	},
	{
		ID: "groq", Name: "Groq", Kind: KindOpenAI, BaseURL: "https://api.groq.com/openai/v1", Region: "global", RequiresKey: true,
		KeyURL: "https://console.groq.com/keys", DocsURL: "https://console.groq.com/docs",
		SuggestedModels: []string{"llama-3.3-70b-versatile"},
	},
	{
		ID: "xai", Name: "xAI Grok", Kind: KindOpenAI, BaseURL: "https://api.x.ai/v1", Region: "global", RequiresKey: true,
		KeyURL: "https://console.x.ai", DocsURL: "https://docs.x.ai",
		SuggestedModels: []string{"grok-4"},
	},
	{
		ID: "mistral", Name: "Mistral AI", Kind: KindOpenAI, BaseURL: "https://api.mistral.ai/v1", Region: "global", RequiresKey: true,
		KeyURL: "https://console.mistral.ai/api-keys", DocsURL: "https://docs.mistral.ai",
		SuggestedModels: []string{"mistral-small-latest", "mistral-large-latest"},
	},
	{
		ID: "ollama", Name: "Ollama", Kind: KindOpenAI, BaseURL: "http://localhost:11434/v1", Region: "local", RequiresKey: false,
		DocsURL: "https://ollama.com", SuggestedModels: []string{"qwen3", "llama3.2"},
	},
	{
		ID: "lmstudio", Name: "LM Studio", Kind: KindOpenAI, BaseURL: "http://localhost:1234/v1", Region: "local", RequiresKey: false,
		DocsURL: "https://lmstudio.ai/docs", SuggestedModels: []string{},
	},
	{
		ID: "custom", Name: "OpenAI Compatible", Kind: KindOpenAI, BaseURL: "", Region: "global", RequiresKey: false,
		SuggestedModels: []string{},
	},
}

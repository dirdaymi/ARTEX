package server

import "net/http"

// Provider presets power the one-click provider cards on System → LLM: each
// entry pre-fills the profile form (format, base URL, suggested model ids, key
// label) so adding NVIDIA NIM, OpenRouter or any known OpenAI-compatible relay
// is a paste-the-key action instead of a documentation dive. The two native
// formats (openrouter, nvidia-nim) carry provider-specific ARTEX behaviour on
// top of the OpenAI wire (defaults, attribution headers, sticky-session
// caching); every other preset is the plain "openai"/"anthropic" format with
// the provider's canonical endpoint.
//
// The catalog is deliberately conservative: model suggestions are only listed
// when the id is stable across the provider's catalog, and the UI always offers
// the live catalog refresh (POST /api/llm/models) as the source of truth.

// ProviderPreset is one entry of the catalog served by GET /api/llm/provider-presets.
type ProviderPreset struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Format   string   `json:"format"` // profile format the preset selects
	BaseURL  string   `json:"base_url"`
	KeyEnv   string   `json:"key_env"`             // conventional environment variable holding the key
	KeyHint  string   `json:"key_hint"`            // key shape example shown as the field placeholder
	DocsURL  string   `json:"docs_url"`            // provider quickstart / key page
	Models   []string `json:"models"`              // suggested model ids (may be empty: refresh the live catalog)
	Note     string   `json:"note,omitempty"`      // one-line provider-specific hint for the operator
	Native   bool     `json:"native"`              // dedicated ARTEX format (vs plain openai-compatible)
	Keyless  bool     `json:"keyless"`             // no API key needed (local Ollama)
	KeyLabel string   `json:"key_label,omitempty"` // override for the key field label
}

// providerPresets is the served catalog, in display order.
var providerPresets = []ProviderPreset{
	{
		ID: "openrouter", Name: "OpenRouter", Format: "openrouter",
		BaseURL: "https://openrouter.ai/api/v1",
		KeyEnv:  "OPENROUTER_API_KEY", KeyHint: "sk-or-v1-…",
		DocsURL: "https://openrouter.ai/docs/quickstart",
		Models:  []string{"openrouter/auto", "anthropic/claude-sonnet-5.5", "deepseek/deepseek-v3.2", "qwen/qwen3-max"},
		Note:    "One key for hundreds of models. Sticky-session prompt caching is enabled automatically for new profiles.",
		Native:  true,
	},
	{
		ID: "nvidia-nim", Name: "NVIDIA NIM", Format: "nvidia-nim",
		BaseURL: "https://integrate.api.nvidia.com/v1",
		KeyEnv:  "NVIDIA_API_KEY", KeyHint: "nvapi-…",
		DocsURL: "https://build.nvidia.com",
		Models:  []string{"meta/llama-3.1-8b-instruct", "meta/llama-3.3-70b-instruct", "deepseek-ai/deepseek-r1"},
		Note:    "NVIDIA's hosted inference API (build.nvidia.com). Keys start with nvapi-.",
		Native:  true,
	},
	{
		ID: "anthropic", Name: "Anthropic", Format: "anthropic",
		BaseURL: "https://api.anthropic.com",
		KeyEnv:  "ANTHROPIC_API_KEY", KeyHint: "sk-ant-…",
		DocsURL: "https://docs.anthropic.com/en/home",
		Models:  []string{"claude-opus-4-8"},
	},
	{
		ID: "openai", Name: "OpenAI", Format: "openai",
		BaseURL: "https://api.openai.com/v1",
		KeyEnv:  "OPENAI_API_KEY", KeyHint: "sk-…",
		DocsURL: "https://platform.openai.com/docs/quickstart",
		Models:  []string{"gpt-4o"},
	},
	{
		ID: "groq", Name: "Groq", Format: "openai",
		BaseURL: "https://api.groq.com/openai/v1",
		KeyEnv:  "GROQ_API_KEY", KeyHint: "gsk_…",
		DocsURL: "https://console.groq.com/docs/quickstart",
		Models:  []string{"llama-3.3-70b-versatile"},
	},
	{
		ID: "deepseek", Name: "DeepSeek", Format: "openai",
		BaseURL: "https://api.deepseek.com/v1",
		KeyEnv:  "DEEPSEEK_API_KEY", KeyHint: "sk-…",
		DocsURL: "https://api-docs.deepseek.com/quick_start",
		Models:  []string{"deepseek-chat", "deepseek-reasoner"},
	},
	{
		ID: "mistral", Name: "Mistral AI", Format: "openai",
		BaseURL: "https://api.mistral.ai/v1",
		KeyEnv:  "MISTRAL_API_KEY", KeyHint: "",
		DocsURL: "https://docs.mistral.ai/getting-started/quickstart",
		Models:  []string{"mistral-large-latest"},
	},
	{
		ID: "xai", Name: "xAI (Grok)", Format: "openai",
		BaseURL: "https://api.x.ai/v1",
		KeyEnv:  "XAI_API_KEY", KeyHint: "xai-…",
		DocsURL: "https://docs.x.ai/development/quickstart",
		Note:    "Refresh the model catalog (↻) to pick a current Grok model id.",
	},
	{
		ID: "fireworks", Name: "Fireworks AI", Format: "openai",
		BaseURL: "https://api.fireworks.ai/inference/v1",
		KeyEnv:  "FIREWORKS_API_KEY", KeyHint: "",
		DocsURL: "https://docs.fireworks.ai/getting-started",
		Note:    "Model ids look like accounts/fireworks/models/<model> — refresh the catalog (↻).",
	},
	{
		ID: "together", Name: "Together AI", Format: "openai",
		BaseURL: "https://api.together.xyz/v1",
		KeyEnv:  "TOGETHER_API_KEY", KeyHint: "",
		DocsURL: "https://docs.together.ai/docs/quickstart",
		Note:    "Refresh the model catalog (↻) to pick a current model id.",
	},
	{
		ID: "ollama", Name: "Ollama (local)", Format: "ollama",
		BaseURL: "http://127.0.0.1:11434/v1",
		KeyEnv:  "", KeyHint: "", Keyless: true,
		KeyLabel: "API key (optional — Ollama runs keyless)",
		DocsURL:  "https://github.com/ollama/ollama/blob/main/docs/api.md",
		Models:   []string{"llama3.2"},
		Note:     "A local or LAN Ollama address must be listed in ARTEX_LLM_PRIVATE_ENDPOINTS for the model list and connection test to reach it.",
	},
}

// pgLLMProviderPresets serves the preset catalog (GET /api/llm/provider-presets).
// Static data, no database needed.
func (s *Server) pgLLMProviderPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "presets": providerPresets})
}

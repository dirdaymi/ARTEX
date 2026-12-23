package agent

// Native provider tests: the openrouter and nvidia-nim formats carry provider
// defaults (base URL, model), speak OpenAI's Chat Completions on the wire, and
// (OpenRouter only) add the attribution headers OpenRouter asks applications to
// send. Everything here runs against a local fake endpoint — no network.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Autumn-27/norma/llm"
)

// fakeChatServer answers every request with one non-streaming chat completion
// and records the last request's path and headers.
func fakeChatServer(t *testing.T, path *string, headers *http.Header) *httptest.Server {
	t.Helper()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*path = r.URL.Path
		*headers = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"1","object":"chat.completion","model":"test-model","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	t.Cleanup(fake.Close)
	return fake
}

func TestConfigFromNativeProviderDefaults(t *testing.T) {
	t.Run("openrouter", func(t *testing.T) {
		c := ConfigFrom("openrouter", "", "", "sk-or-x", "")
		if c.Format != FormatOpenRouter || c.Provider() != "openrouter" {
			t.Fatalf("format/provider: %q / %q", c.Format, c.Provider())
		}
		if c.BaseURL != DefaultOpenRouterBaseURL {
			t.Errorf("base URL: want %q, got %q", DefaultOpenRouterBaseURL, c.BaseURL)
		}
		if c.Model != defaultOpenRouterModel {
			t.Errorf("model: want %q, got %q", defaultOpenRouterModel, c.Model)
		}
		if !c.NeedsAPIKey() {
			t.Error("openrouter must require an API key")
		}
		// A pasted full endpoint URL is tolerated down to the /v1 root.
		c2 := ConfigFrom("openrouter", "m", "https://openrouter.ai/api/v1/chat/completions", "k", "")
		if c2.BaseURL != "https://openrouter.ai/api/v1" {
			t.Errorf("suffix strip: got %q", c2.BaseURL)
		}
	})
	t.Run("nvidia-nim", func(t *testing.T) {
		c := ConfigFrom("nvidia-nim", "", "", "nvapi-x", "")
		if c.Format != FormatNVIDIaNim || c.Provider() != "nvidia-nim" {
			t.Fatalf("format/provider: %q / %q", c.Format, c.Provider())
		}
		if c.BaseURL != DefaultNVIDIaNimBaseURL {
			t.Errorf("base URL: want %q, got %q", DefaultNVIDIaNimBaseURL, c.BaseURL)
		}
		if c.Model != defaultNVIDIaNimModel {
			t.Errorf("model: want %q, got %q", defaultNVIDIaNimModel, c.Model)
		}
		if !c.NeedsAPIKey() {
			t.Error("nvidia-nim must require an API key")
		}
	})
}

func TestFromEnvNativeProviders(t *testing.T) {
	t.Run("openrouter key", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_PROVIDER", "openrouter")
		t.Setenv("OPENROUTER_API_KEY", "sk-or-env")
		t.Setenv("OPENAI_API_KEY", "")
		c, ok := FromEnv()
		if !ok {
			t.Fatal("FromEnv must accept OPENROUTER_API_KEY")
		}
		if c.Format != FormatOpenRouter || c.APIKey != "sk-or-env" || c.BaseURL != DefaultOpenRouterBaseURL {
			t.Fatalf("cfg: %+v", c)
		}
	})
	t.Run("openrouter does not inherit the openai key", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_PROVIDER", "openrouter")
		t.Setenv("OPENROUTER_API_KEY", "")
		t.Setenv("OPENAI_API_KEY", "sk-should-not-leak")
		if _, ok := FromEnv(); ok {
			t.Fatal("openrouter must not fall back to OPENAI_API_KEY")
		}
	})
	t.Run("nvidia-nim keys", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_PROVIDER", "nvidia-nim")
		t.Setenv("NVIDIA_API_KEY", "")
		t.Setenv("NIM_API_KEY", "nvapi-env")
		c, ok := FromEnv()
		if !ok || c.Format != FormatNVIDIaNim || c.APIKey != "nvapi-env" {
			t.Fatalf("NIM_API_KEY fallback: ok=%v cfg=%+v", ok, c)
		}
		t.Setenv("NVIDIA_API_KEY", "nvapi-primary")
		if c, ok := FromEnv(); !ok || c.APIKey != "nvapi-primary" {
			t.Fatalf("NVIDIA_API_KEY must win: ok=%v cfg=%+v", ok, c)
		}
	})
}

// The native formats ride OpenAI's Chat Completions on the wire: the provider
// posts to <base>/chat/completions, and — for OpenRouter only — carries the
// HTTP-Referer / X-Title attribution headers. A plain openai profile must NOT
// get those headers.
func TestNewProviderNativeWire(t *testing.T) {
	run := func(t *testing.T, provider string) (string, http.Header) {
		t.Helper()
		var path string
		var hdr http.Header
		fake := fakeChatServer(t, &path, &hdr) // closed by the helper's t.Cleanup
		cfg := ConfigFrom(provider, "test-model", fake.URL+"/v1", "test-key", "")
		cfg.Stream = false
		prov, err := cfg.NewProvider()
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, _, _, err := prov.Complete(ctx, llm.CompletionRequest{
			System:   []string{"probe"},
			Messages: []llm.Message{llm.UserText("ping")},
		}); err != nil {
			t.Fatalf("Complete: %v", err)
		}
		return path, hdr
	}

	t.Run("openrouter", func(t *testing.T) {
		path, hdr := run(t, "openrouter")
		if path != "/v1/chat/completions" {
			t.Errorf("path: want /v1/chat/completions, got %q", path)
		}
		if got := hdr.Get("HTTP-Referer"); got != openRouterReferer {
			t.Errorf("HTTP-Referer: want %q, got %q", openRouterReferer, got)
		}
		if got := hdr.Get("X-Title"); got != "ARTEX" {
			t.Errorf("X-Title: want ARTEX, got %q", got)
		}
		if got := hdr.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization: got %q", got)
		}
	})
	t.Run("nvidia-nim", func(t *testing.T) {
		path, hdr := run(t, "nvidia-nim")
		if path != "/v1/chat/completions" {
			t.Errorf("path: want /v1/chat/completions, got %q", path)
		}
		if got := hdr.Get("HTTP-Referer"); got != "" {
			t.Errorf("nvidia-nim must not send OpenRouter attribution, got %q", got)
		}
	})
	t.Run("plain openai sends no attribution", func(t *testing.T) {
		_, hdr := run(t, "openai")
		if got := hdr.Get("HTTP-Referer"); got != "" {
			t.Errorf("openai format must not send HTTP-Referer, got %q", got)
		}
		if got := hdr.Get("X-Title"); got != "" {
			t.Errorf("openai format must not send X-Title, got %q", got)
		}
	})
}

// CachePolicy resolves the native formats against their own default endpoint
// (OpenRouter's policy entry: sticky-session x-session-id on auto).
func TestCachePolicyNativeFormats(t *testing.T) {
	c := ConfigFrom("openrouter", "m", "", "k", "")
	c.Options.SessionHeaderMode = "auto"
	p, err := c.CachePolicy()
	if err != nil {
		t.Fatal(err)
	}
	if p.Platform != "openrouter" || p.SessionHeader != "x-session-id" {
		t.Fatalf("policy: %+v", p)
	}
	n := ConfigFrom("nvidia-nim", "m", "", "k", "")
	pn, err := n.CachePolicy()
	if err != nil {
		t.Fatal(err)
	}
	if pn.Platform != "nvidia-nim" {
		t.Fatalf("nim policy: %+v", pn)
	}
}

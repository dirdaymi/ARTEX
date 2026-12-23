package server

// GET /api/llm/provider-presets serves the one-click provider catalog for the
// System → LLM page. Static data — no database, no network.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderPresetsCatalog(t *testing.T) {
	s := &Server{}
	rec := httptest.NewRecorder()
	s.pgLLMProviderPresets(rec, httptest.NewRequest(http.MethodGet, "/api/llm/provider-presets", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK      bool `json:"ok"`
		Presets []struct {
			ID      string   `json:"id"`
			Format  string   `json:"format"`
			BaseURL string   `json:"base_url"`
			Native  bool     `json:"native"`
			Keyless bool     `json:"keyless"`
			Models  []string `json:"models"`
		} `json:"presets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.OK || len(out.Presets) == 0 {
		t.Fatalf("catalog: %+v", out)
	}
	byID := map[string]int{}
	for i, p := range out.Presets {
		if p.ID == "" || p.Format == "" {
			t.Errorf("preset %d missing id/format: %+v", i, p)
		}
		byID[p.ID] = i
	}
	or, ok := byID["openrouter"]
	if !ok {
		t.Fatal("openrouter preset missing")
	}
	if out.Presets[or].Format != "openrouter" || !out.Presets[or].Native || out.Presets[or].BaseURL != "https://openrouter.ai/api/v1" {
		t.Errorf("openrouter preset: %+v", out.Presets[or])
	}
	nim, ok := byID["nvidia-nim"]
	if !ok {
		t.Fatal("nvidia-nim preset missing")
	}
	if out.Presets[nim].Format != "nvidia-nim" || !out.Presets[nim].Native || out.Presets[nim].BaseURL != "https://integrate.api.nvidia.com/v1" {
		t.Errorf("nvidia-nim preset: %+v", out.Presets[nim])
	}
	if ol, ok := byID["ollama"]; ok && !out.Presets[ol].Keyless {
		t.Errorf("ollama preset must be keyless: %+v", out.Presets[ol])
	}
}

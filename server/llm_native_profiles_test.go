package server

// Native provider profile formats (openrouter, nvidia-nim): saving, the
// OpenRouter sticky-session default for NEW profiles, prompt_cache_key
// acceptance on the Chat-Completions wire, and the at-rest encryption of the
// stored key. Runs against the local fake model server through the private
// endpoints allowlist — no network.

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/llmpolicy"
)

func TestSaveNativeProviderProfiles(t *testing.T) {
	m, s := runtimeGuardServer(t)
	fake, _ := fakeModelServer(t)
	t.Setenv(LLMPrivateEndpointsEnv, fake.Listener.Addr().String())
	base := fake.URL + "/v1"
	name := fmt.Sprintf("t-native-%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM llm_profiles WHERE name LIKE $1`, name+"%") })

	// A new OpenRouter profile with no explicit affinity mode gets auto
	// sticky-session (OpenRouter's documented prompt-cache routing).
	rec := saveProfileRequest(s, map[string]any{
		"name": name + "-or", "format": "openrouter", "model": "probe-model",
		"base_url": base, "api_key": "synthetic-openrouter-key", "streaming": false,
	})
	if rec.Code != 200 {
		t.Fatalf("save openrouter: HTTP %d %s", rec.Code, rec.Body.String())
	}
	var saved struct{ ID int64 }
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil || saved.ID == 0 {
		t.Fatalf("save answer %q: %v", rec.Body.String(), err)
	}
	p, err := m.pg.ProfileByID(saved.ID)
	if err != nil || p == nil {
		t.Fatalf("reload: %v", err)
	}
	if p.Format != "openrouter" {
		t.Errorf("format: want openrouter, got %q", p.Format)
	}
	if p.Options.SessionHeaderMode != llmpolicy.Auto {
		t.Errorf("new openrouter profile must default to auto session affinity, got %q", p.Options.SessionHeaderMode)
	}
	if p.APIKey != "synthetic-openrouter-key" {
		t.Error("stored key did not round-trip")
	}
	// The key is sealed at rest: the raw column never holds the plaintext.
	var raw string
	if err := m.pg.QueryRow(`SELECT api_key FROM llm_profiles WHERE id=$1`, saved.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "enc:v1:") {
		t.Errorf("api_key is not encrypted at rest (prefix %q)", raw[:min(len(raw), 12)])
	}

	// An explicit mode on an existing profile is respected (no auto override).
	rec = saveProfileRequest(s, map[string]any{
		"id": saved.ID, "name": name + "-or", "format": "openrouter", "model": "probe-model",
		"base_url": base, "session_header_mode": "off",
	})
	if rec.Code != 200 {
		t.Fatalf("update openrouter: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if p, err := m.pg.ProfileByID(saved.ID); err != nil || p == nil || p.Options.SessionHeaderMode != llmpolicy.Off {
		t.Fatalf("explicit off must survive: %+v %v", p, err)
	}

	// NVIDIA NIM saves like any other cloud format.
	rec = saveProfileRequest(s, map[string]any{
		"name": name + "-nim", "format": "nvidia-nim", "model": "probe-model",
		"base_url": base, "api_key": "synthetic-nim-key", "streaming": false,
	})
	if rec.Code != 200 {
		t.Fatalf("save nvidia-nim: HTTP %d %s", rec.Code, rec.Body.String())
	}

	// prompt_cache_key travels in the Chat Completions body: the native
	// openrouter format accepts it, anthropic does not.
	rec = saveProfileRequest(s, map[string]any{
		"name": name + "-cache", "format": "openrouter", "model": "probe-model",
		"base_url": base, "api_key": "synthetic-openrouter-key",
		"prompt_cache_key_mode": "session",
	})
	if rec.Code != 200 {
		t.Fatalf("openrouter + prompt_cache_key session: HTTP %d %s", rec.Code, rec.Body.String())
	}
	rec = saveProfileRequest(s, map[string]any{
		"name": name + "-cache2", "format": "anthropic", "model": "probe-model",
		"base_url": base, "api_key": "synthetic-key",
		"prompt_cache_key_mode": "session",
	})
	if rec.Code != 400 {
		t.Fatalf("anthropic + prompt_cache_key session: HTTP %d, want 400", rec.Code)
	}
}

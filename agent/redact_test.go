package agent

// RedactSecrets guards every text path that leaves the server: a hostile or
// broken gateway that echoes the request it received must not be able to turn
// an ARTEX error response or log line into a credential leak.

import (
	"strings"
	"testing"
)

func TestRedactSecretsExactValues(t *testing.T) {
	key := "sk-or-v1-abcdef0123456789"
	text := `gateway said: unauthorized for key ` + key + ` (route /v1/chat/completions)`
	got := RedactSecrets(text, key)
	if strings.Contains(got, key) {
		t.Fatalf("exact secret survived: %q", got)
	}
	if !strings.Contains(got, redactedPlaceholder) {
		t.Fatalf("placeholder missing: %q", got)
	}
	// Surrounding text is preserved.
	if !strings.Contains(got, "unauthorized for key") || !strings.Contains(got, "(route /v1/chat/completions)") {
		t.Fatalf("context lost: %q", got)
	}
}

func TestRedactSecretsShortValuesSkipped(t *testing.T) {
	// A short "secret" would over-match ordinary words: it is not replaced
	// verbatim (the generic patterns still apply to real key shapes).
	got := RedactSecrets("token ab", "ab")
	if got != "token ab" {
		t.Fatalf("short secret must be skipped: %q", got)
	}
}

func TestRedactSecretsGenericPatterns(t *testing.T) {
	cases := []string{
		`Authorization: Bearer sk-proj-abcdefgh1234567890`,
		`{"error":"invalid api key nvapi-0123456789abcdef"}`,
		`key gsk_abcdefghijklmnopQRSTUVWX rejected`,
		`xai-abcdefghijklmnopqrst not valid`,
		`sk-or-v1_zzzzzzzzzzzzzz leaked`,
		`{"api_key": "super-secret-value-123"}`,
		`"x-api-key": "another-secret-value"`,
	}
	for _, in := range cases {
		got := RedactSecrets(in)
		if strings.Contains(got, in) && !strings.Contains(got, redactedPlaceholder) {
			t.Errorf("pattern not redacted: %q -> %q", in, got)
		}
		if !strings.Contains(got, redactedPlaceholder) {
			t.Errorf("no placeholder for %q -> %q", in, got)
		}
	}
}

func TestRedactSecretsLeavesOrdinaryTextAlone(t *testing.T) {
	in := `status 401: invalid_api_key — check the model id and the base URL (openai, https://api.example.com/v1)`
	if got := RedactSecrets(in); got != in {
		t.Fatalf("ordinary error text was modified:\n in: %q\nout: %q", in, got)
	}
}

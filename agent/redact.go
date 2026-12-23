package agent

// RedactSecrets removes credential-shaped strings from text that is about to
// leave the server: API error responses, log records, diagnostics. Two layers:
//
//  1. exact values — every secret the caller names (a profile's API key, a
//     proxy password) is replaced wherever it appears verbatim;
//  2. generic patterns — key shapes common across LLM providers (sk-…, nvapi-…,
//     gsk_…, xai-…, Bearer tokens) are masked even when the exact value is
//     unknown, so a third-party body that echoes a credential back (a misbehaving
//     gateway quoting the request it received, an error page dumping headers)
//     cannot turn ARTEX's own responses or logs into a key leak.
//
// It is deliberately conservative: it only ever REMOVES characters, never
// rewrites structure, and a false positive on an 8+ char token-shaped string
// costs a diagnostic its token, while a miss costs the credential.
import (
	"regexp"
	"strings"
)

var redactPatterns = []*regexp.Regexp{
	// Authorization / proxy-authorization style header values.
	regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9\-._~+/]{8,}=*`),
	// OpenAI family: sk-..., sk-ant-..., sk-proj-..., sk-or-v1-... (all start
	// with sk- and continue with key-ish characters).
	regexp.MustCompile(`\bsk-[A-Za-z0-9\-_]{8,}\b`),
	// NVIDIA NIM keys: nvapi-...
	regexp.MustCompile(`\bnvapi-[A-Za-z0-9\-_]{8,}\b`),
	// Groq keys: gsk_...
	regexp.MustCompile(`\bgsk_[A-Za-z0-9\-_]{8,}\b`),
	// x.ai keys: xai-...
	regexp.MustCompile(`\bxai-[A-Za-z0-9\-_]{8,}\b`),
	// Credential-shaped JSON fields ("api_key": "...", "authorization": "...").
	regexp.MustCompile(`(?i)"(api[_-]?key|authorization|x-api-key)"\s*:\s*"[^"]{8,}"`),
}

const redactedPlaceholder = "[redacted]"

// RedactSecrets returns text with the named secrets and any credential-shaped
// token masked. Secrets shorter than 8 characters are skipped for exact
// replacement (a short string would over-match ordinary words) but the generic
// patterns still apply.
func RedactSecrets(text string, secrets ...string) string {
	for _, s := range secrets {
		if len(strings.TrimSpace(s)) >= 8 {
			text = strings.ReplaceAll(text, strings.TrimSpace(s), redactedPlaceholder)
		}
	}
	for _, re := range redactPatterns {
		text = re.ReplaceAllString(text, redactedPlaceholder)
	}
	return text
}

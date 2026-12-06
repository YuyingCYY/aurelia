package ai

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	reEmail      = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	reTWID       = regexp.MustCompile(`\b[A-Z][12]\d{8}\b`)
	reCardDashed = regexp.MustCompile(`\b\d{4}[-\s]\d{4}[-\s]\d{4}[-\s]\d{4}\b`)
	reTWPhone    = regexp.MustCompile(`\b09\d{2}[-\s]?\d{3}[-\s]?\d{3}\b`)
	reLongDigits = regexp.MustCompile(`\b\d{10,19}\b`)
)

// sensitiveKeys are stripped entirely from any map/object before sending to Gemini.
var sensitiveKeys = map[string]bool{
	"email":          true,
	"display_name":   true,
	"full_name":      true,
	"user_name":      true,
	"phone":          true,
	"mobile":         true,
	"password":       true,
	"password_hash":  true,
	"api_key":        true,
	"gemini_api_key": true,
	"totp_secret":    true,
	"account_number": true,
	"card_number":    true,
	"iban":           true,
	"ip_address":     true,
}

// SanitizeText redacts emails, Taiwan national IDs, credit card numbers, phone numbers,
// and long bank account numbers while preserving financial decimal amounts and stock symbols.
func SanitizeText(s string) string {
	if s == "" {
		return s
	}
	out := reEmail.ReplaceAllString(s, "[REDACTED_EMAIL]")
	out = reTWID.ReplaceAllString(out, "[REDACTED_ID]")
	out = reCardDashed.ReplaceAllString(out, "[REDACTED_CARD]")
	out = reTWPhone.ReplaceAllString(out, "[REDACTED_PHONE]")
	out = reLongDigits.ReplaceAllString(out, "[REDACTED_ACCOUNT]")
	return out
}

// StripPII converts any Go value through JSON normalization and recursively removes
// sensitive keys and redacts PII patterns from all string values.
func StripPII(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil
	}
	return scrubValue(generic)
}

func scrubValue(v any) any {
	switch val := v.(type) {
	case string:
		return SanitizeText(val)
	case []any:
		out := make([]any, 0, len(val))
		for _, item := range val {
			out = append(out, scrubValue(item))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			if sensitiveKeys[strings.ToLower(strings.TrimSpace(k))] {
				continue
			}
			out[k] = scrubValue(item)
		}
		return out
	default:
		return val
	}
}

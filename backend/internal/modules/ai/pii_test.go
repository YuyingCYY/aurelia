package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStripPII_RedactsSensitivePatternsAndKeysButPreservesFinancialNumbers(t *testing.T) {
	input := map[string]any{
		"email":          "secret@example.com",
		"display_name":   "王小明",
		"account_number": "12345678901234",
		"category_name":  "餐飲 (聯絡 alice@test.org 或 0912-345-678)",
		"loan_name":      "房貸 A123456789 卡號 4111-2222-3333-4444 帳號 00812345678901",
		"total_expense":  "12500.0000",
		"symbol":         "2330.TW",
		"year_month":     "2026-12",
	}

	cleaned := StripPII(input)
	rawBytes, err := json.Marshal(cleaned)
	if err != nil {
		t.Fatalf("marshal cleaned: %v", err)
	}
	raw := string(rawBytes)

	forbidden := []string{
		"secret@example.com",
		"王小明",
		"alice@test.org",
		"0912-345-678",
		"A123456789",
		"4111-2222-3333-4444",
		"00812345678901",
		"12345678901234",
		`"email"`,
		`"display_name"`,
		`"account_number"`,
	}
	for _, f := range forbidden {
		if strings.Contains(raw, f) {
			t.Fatalf("PII leaked in scrubbed output (%q): %s", f, raw)
		}
	}

	preserved := []string{
		"12500.0000",
		"2330.TW",
		"2026-12",
		"[REDACTED_EMAIL]",
		"[REDACTED_PHONE]",
		"[REDACTED_ID]",
		"[REDACTED_CARD]",
		"[REDACTED_ACCOUNT]",
	}
	for _, p := range preserved {
		if !strings.Contains(raw, p) {
			t.Fatalf("expected %q to be present in output: %s", p, raw)
		}
	}
}

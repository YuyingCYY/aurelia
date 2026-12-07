package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// UTF8BOM allows Microsoft Excel to open UTF-8 Traditional Chinese CSV files without garbled text.
var UTF8BOM = []byte{0xEF, 0xBB, 0xBF}

// EscapeCSVFormula neutralizes CSV/Excel Formula Injection (CWE-1236) by prefixing a single quote
// whenever a text cell begins with '=', '+', '-', '@', tab, or carriage return.
func EscapeCSVFormula(s string) string {
	if s == "" {
		return s
	}
	trimmedLeft := strings.TrimLeft(s, " ")
	if trimmedLeft == "" {
		return s
	}
	switch trimmedLeft[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

// TransactionFingerprint builds a deterministic deduplication hash for an imported transaction.
func TransactionFingerprint(txDate, txType, amountFixed4, note string) string {
	normalized := strings.Join([]string{
		strings.TrimSpace(txDate),
		strings.ToUpper(strings.TrimSpace(txType)),
		strings.TrimSpace(amountFixed4),
		strings.ToLower(strings.TrimSpace(note)),
	}, "|")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// ColumnMapping maps user CSV header names (or 0-based column names) to Aurelia transaction fields.
type ColumnMapping struct {
	DateCol     string `json:"date_col"`
	AmountCol   string `json:"amount_col"`
	TypeCol     string `json:"type_col"`
	CurrencyCol string `json:"currency_col"`
	CategoryCol string `json:"category_col"`
	NoteCol     string `json:"note_col"`
}

// GuessColumnMapping auto-detects common Chinese and English bank statement headers.
func GuessColumnMapping(headers []string) ColumnMapping {
	var m ColumnMapping
	for _, raw := range headers {
		h := strings.TrimSpace(raw)
		low := strings.ToLower(h)
		switch {
		case m.DateCol == "" && (strings.Contains(low, "date") || strings.Contains(h, "日期")):
			m.DateCol = h
		case m.AmountCol == "" && (strings.Contains(low, "amount") || strings.Contains(h, "金額")):
			m.AmountCol = h
		case m.TypeCol == "" && (low == "type" || strings.Contains(h, "類型") || strings.Contains(h, "收支")):
			m.TypeCol = h
		case m.CurrencyCol == "" && (strings.Contains(low, "currency") || strings.Contains(h, "幣別")):
			m.CurrencyCol = h
		case m.CategoryCol == "" && (strings.Contains(low, "category") || strings.Contains(h, "類別") || strings.Contains(h, "分類")):
			m.CategoryCol = h
		case m.NoteCol == "" && (strings.Contains(low, "note") || strings.Contains(low, "memo") || strings.Contains(low, "desc") || strings.Contains(h, "備註") || strings.Contains(h, "摘要") || strings.Contains(h, "說明")):
			m.NoteCol = h
		}
	}
	return m
}

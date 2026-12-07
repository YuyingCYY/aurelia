package transfer

import "testing"

func TestEscapeCSVFormula_NeutralizesInjectionPayloads(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"=SUM(A1:A10)", "'=SUM(A1:A10)"},
		{"+CMD|' /C calc'!A0", "'+CMD|' /C calc'!A0"},
		{"-2+3", "'-2+3"},
		{"@SUM(1+1)", "'@SUM(1+1)"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=1+1", "'\r=1+1"},
		{"  =HYPERLINK()", "'  =HYPERLINK()"},
		{"午餐便當 180 元", "午餐便當 180 元"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := EscapeCSVFormula(tc.in); got != tc.want {
			t.Fatalf("EscapeCSVFormula(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestGuessColumnMapping_ChineseAndEnglishHeaders(t *testing.T) {
	zh := GuessColumnMapping([]string{"日期", "收支類型", "金額", "幣別", "分類", "摘要備註"})
	if zh.DateCol != "日期" || zh.AmountCol != "金額" || zh.TypeCol != "收支類型" || zh.CategoryCol != "分類" || zh.NoteCol != "摘要備註" {
		t.Fatalf("unexpected zh mapping: %+v", zh)
	}

	en := GuessColumnMapping([]string{"tx_date", "type", "amount", "currency", "category", "note"})
	if en.DateCol != "tx_date" || en.AmountCol != "amount" || en.TypeCol != "type" || en.NoteCol != "note" {
		t.Fatalf("unexpected en mapping: %+v", en)
	}
}

func TestTransactionFingerprint_DeterministicAndCaseInsensitive(t *testing.T) {
	fp1 := TransactionFingerprint("2026-12-01", "expense", "180.0000", "Coffee Shop ")
	fp2 := TransactionFingerprint("2026-12-01", "EXPENSE", "180.0000", "coffee shop")
	if fp1 != fp2 {
		t.Fatalf("fingerprints should match: %s vs %s", fp1, fp2)
	}
}

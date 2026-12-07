package portfolio

import "testing"

func TestNormalizeSymbol(t *testing.T) {
	cases := []struct {
		symbol string
		market string
		want   string
	}{
		{"2330", "TW", "2330.TW"},
		{" 0050 ", "TW", "0050.TW"},
		{"2330.tw", "TW", "2330.TW"},
		{"6488.two", "TW", "6488.TWO"},
		{"nvda", "US", "NVDA"},
		{"brk.b", "US", "BRK.B"},
		{"", "TW", ""},
	}
	for _, tc := range cases {
		if got := NormalizeSymbol(tc.symbol, tc.market); got != tc.want {
			t.Fatalf("NormalizeSymbol(%q, %q) = %q, want %q", tc.symbol, tc.market, got, tc.want)
		}
	}
}

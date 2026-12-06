package portfolio

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

type stubProvider struct {
	name   string
	quotes []QuoteData
	err    error
}

func (s *stubProvider) Name() string { return s.name }
func (s *stubProvider) FetchQuotes(_ context.Context, _ []string) ([]QuoteData, error) {
	return s.quotes, s.err
}

func TestFallbackMarketProvider(t *testing.T) {
	fb := &FallbackMarketProvider{
		Primary: &stubProvider{name: "PRIMARY", err: errors.New("429 rate limited")},
		Secondary: &stubProvider{
			name: "FALLBACK",
			quotes: []QuoteData{
				{Symbol: "NVDA", Close: decimal.RequireFromString("135.50"), Source: "FALLBACK"},
			},
		},
	}

	quotes, err := fb.FetchQuotes(context.Background(), []string{"NVDA"})
	if err != nil || len(quotes) != 1 || quotes[0].Source != "FALLBACK" {
		t.Fatalf("expected fallback quote, got quotes=%+v err=%v", quotes, err)
	}
}

func TestIsPriceStale(t *testing.T) {
	// Trade date Friday 2026-12-04:
	// Monday 12-07 = 1 trading day (fresh)
	// Wednesday 12-09 = 3 trading days (fresh)
	// Thursday 12-10 = 4 trading days (STALE!)
	fri := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)

	if IsPriceStale(fri, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected Monday (1 trading day after Friday) NOT to be stale")
	}
	if IsPriceStale(fri, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected Wednesday (3 trading days after Friday) NOT to be stale")
	}
	if !IsPriceStale(fri, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("expected Thursday (4 trading days after Friday) to be STALE")
	}
}

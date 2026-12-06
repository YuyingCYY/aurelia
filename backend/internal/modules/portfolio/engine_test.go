package portfolio

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestReplayWeightedAverageCost_BuysPartialSellAndUnrealized(t *testing.T) {
	// Buy 1000 @ 500 (fee 712) = 500,712
	// Buy 1000 @ 600 (fee 855) = 600,855 -> total 2000 shares, cost 1,101,567, avg = 550.7835
	// Sell 500 @ 700 (fee 498, tax 1050) -> net proceeds = 348,452; cost removed = 275,391.75; realized = +73,060.25
	// Remaining: 1500 shares, costBasis = 826,175.25, avg = 550.7835
	closePrice := d("720")
	snap, err := ReplayWeightedAverageCost([]TradeEvent{
		{Action: "BUY", Shares: d("1000"), Price: d("500"), Fee: d("712"), Tax: d("0")},
		{Action: "BUY", Shares: d("1000"), Price: d("600"), Fee: d("855"), Tax: d("0")},
		{Action: "SELL", Shares: d("500"), Price: d("700"), Fee: d("498"), Tax: d("1050")},
	}, &closePrice)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.HeldShares.StringFixed(0) != "1500" {
		t.Fatalf("held = %s, want 1500", snap.HeldShares)
	}
	if snap.AvgCost.StringFixed(4) != "550.7835" {
		t.Fatalf("avg = %s, want 550.7835", snap.AvgCost.StringFixed(4))
	}
	if snap.RealizedPnL.StringFixed(2) != "73060.25" {
		t.Fatalf("realized = %s, want 73060.25", snap.RealizedPnL.StringFixed(2))
	}
	// Market value = 1500 * 720 = 1,080,000; unrealized = 1,080,000 - 826,175.25 = 253,824.75
	if snap.MarketValue.StringFixed(2) != "1080000.00" || snap.UnrealizedPnL.StringFixed(2) != "253824.75" {
		t.Fatalf("mv=%v unrealized=%v", snap.MarketValue, snap.UnrealizedPnL)
	}
}

func TestReplayWeightedAverageCost_FullExitThenReEntry(t *testing.T) {
	// Buy 100 @ 100 -> Sell 100 @ 150 (full exit) -> Buy 50 @ 200
	// Avg cost MUST reset cleanly to 200.0000 without old cost pollution!
	snap, err := ReplayWeightedAverageCost([]TradeEvent{
		{Action: "BUY", Shares: d("100"), Price: d("100")},
		{Action: "SELL", Shares: d("100"), Price: d("150")},
		{Action: "BUY", Shares: d("50"), Price: d("200")},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.HeldShares.StringFixed(0) != "50" || snap.AvgCost.StringFixed(4) != "200.0000" {
		t.Fatalf("re-entry avg cost polluted: held=%s avg=%s", snap.HeldShares, snap.AvgCost.StringFixed(4))
	}
	if snap.RealizedPnL.StringFixed(2) != "5000.00" {
		t.Fatalf("realized = %s, want 5000.00", snap.RealizedPnL.StringFixed(2))
	}
}

func TestReplayWeightedAverageCost_OversellFractionalAndStockDividend(t *testing.T) {
	// 1. Oversell MUST fail with ErrInsufficientShares
	_, err := ReplayWeightedAverageCost([]TradeEvent{
		{Action: "BUY", Shares: d("10"), Price: d("100")},
		{Action: "SELL", Shares: d("10.000001"), Price: d("110")},
	}, nil)
	if !errors.Is(err, ErrInsufficientShares) {
		t.Fatalf("expected ErrInsufficientShares, got %v", err)
	}

	// 2. US Fractional shares (0.123456) + Stock Dividend dilutes avg cost
	snap, err := ReplayWeightedAverageCost([]TradeEvent{
		{Action: "BUY", Shares: d("1.000000"), Price: d("100")},
		{Action: "BUY", Shares: d("0.123456"), Price: d("100")},
		{Action: "STOCK_DIVIDEND", Shares: d("0.123456")},
		{Action: "DIVIDEND", TotalAmount: d("5.50")},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.HeldShares.StringFixed(6) != "1.246912" {
		t.Fatalf("fractional held = %s, want 1.246912", snap.HeldShares.StringFixed(6))
	}
	if snap.CostBasis.StringFixed(4) != "112.3456" {
		t.Fatalf("cost basis changed on stock dividend: %s", snap.CostBasis.StringFixed(4))
	}
	if snap.TotalDividends.StringFixed(2) != "5.50" {
		t.Fatalf("dividends = %s, want 5.50", snap.TotalDividends.StringFixed(2))
	}
}

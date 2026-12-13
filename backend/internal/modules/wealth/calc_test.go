package wealth

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestFXTable_Convert_PrecisionDirectInverseAndCrossRate(t *testing.T) {
	fx := FXTable{
		"USD/TWD": decimal.RequireFromString("32.150000"),
		"USD/JPY": decimal.RequireFromString("150.000000"),
	}

	// Direct USD -> TWD
	got, ok := fx.Convert(decimal.RequireFromString("100.50"), "USD", "TWD")
	if !ok || !got.Equal(decimal.RequireFromString("3231.0750")) {
		t.Fatalf("USD->TWD = %s (ok=%v), want 3231.0750", got.String(), ok)
	}

	// Inverse TWD -> USD
	inv, ok := fx.Convert(decimal.RequireFromString("3215"), "TWD", "USD")
	if !ok || !inv.Equal(decimal.RequireFromString("100.0000")) {
		t.Fatalf("TWD->USD = %s (ok=%v), want 100.0000", inv.String(), ok)
	}

	// Cross rate JPY -> USD -> TWD (15000 JPY = 100 USD = 3215 TWD)
	cross, ok := fx.Convert(decimal.RequireFromString("15000"), "JPY", "TWD")
	if !ok || !cross.Equal(decimal.RequireFromString("3215.0000")) {
		t.Fatalf("JPY->TWD cross = %s (ok=%v), want 3215.0000", cross.String(), ok)
	}

	// Missing rate graceful fallback
	fb, ok := fx.Convert(decimal.RequireFromString("50"), "EUR", "TWD")
	if ok || !fb.Equal(decimal.RequireFromString("50.0000")) {
		t.Fatalf("EUR->TWD fallback = %s (ok=%v), want 50.0000 ok=false", fb.String(), ok)
	}
}

func TestComputeNetWorthBreakdown_MultiCurrencyAndLiabilities(t *testing.T) {
	fx := FXTable{
		"USD/TWD": decimal.RequireFromString("32.150000"),
	}

	accounts := []AccountValue{
		{Type: "BANK", Currency: "TWD", Balance: decimal.RequireFromString("100000")},
		{Type: "BROKERAGE", Currency: "USD", Balance: decimal.RequireFromString("1000")}, // 32,150 TWD
		{Type: "CREDIT_CARD", Currency: "TWD", Balance: decimal.RequireFromString("-12000")},
	}
	holdings := []HoldingValue{
		{
			Currency:    "USD",
			MarketValue: decimal.RequireFromString("2000"), // 64,300 TWD
			CostBasis:   decimal.RequireFromString("1800"), // 57,870 TWD
		},
	}
	loans := []LoanValue{
		{Currency: "TWD", PrincipalRemaining: decimal.RequireFromString("50000")},
	}

	got := ComputeNetWorthBreakdown("TWD", accounts, holdings, loans, fx)
	if !got.CashTotal.Equal(decimal.RequireFromString("132150.0000")) {
		t.Fatalf("CashTotal = %s, want 132150.0000", got.CashTotal)
	}
	if !got.StockMarketValue.Equal(decimal.RequireFromString("64300.0000")) {
		t.Fatalf("StockMarketValue = %s, want 64300.0000", got.StockMarketValue)
	}
	if !got.StockCostBasis.Equal(decimal.RequireFromString("57870.0000")) {
		t.Fatalf("StockCostBasis = %s, want 57870.0000", got.StockCostBasis)
	}
	if !got.LiabilitiesTotal.Equal(decimal.RequireFromString("62000.0000")) {
		t.Fatalf("LiabilitiesTotal = %s, want 62000.0000", got.LiabilitiesTotal)
	}
	// 132150 + 64300 - 62000 = 134450
	if !got.NetWorth.Equal(decimal.RequireFromString("134450.0000")) {
		t.Fatalf("NetWorth = %s, want 134450.0000", got.NetWorth)
	}
}

func TestEvaluateBudgetStatus_Thresholds(t *testing.T) {
	limit := decimal.RequireFromString("10000")
	cases := []struct {
		spent     string
		threshold int16
		wantStat  string
		wantPct   string
	}{
		{"7999", 80, "OK", "79.99"},
		{"8000", 80, "WARNING", "80.00"},
		{"9999", 80, "WARNING", "99.99"},
		{"10000", 80, "EXCEEDED", "100.00"},
		{"12500", 80, "EXCEEDED", "125.00"},
		{"8500", 90, "OK", "85.00"},
		{"9000", 90, "WARNING", "90.00"},
	}

	for _, tc := range cases {
		eval := EvaluateBudgetStatus(decimal.RequireFromString(tc.spent), limit, tc.threshold)
		if eval.Status != tc.wantStat || eval.UsagePercent.StringFixed(2) != tc.wantPct {
			t.Fatalf("spent=%s threshold=%d -> got status=%s pct=%s, want status=%s pct=%s",
				tc.spent, tc.threshold, eval.Status, eval.UsagePercent.StringFixed(2), tc.wantStat, tc.wantPct)
		}
	}
}

func TestFXTable_ConvertStrict_MissingRateReturnsExplicitError(t *testing.T) {
	fx := FXTable{
		"USD/TWD": decimal.RequireFromString("32.15"),
		"USD/JPY": decimal.RequireFromString("150.00"),
	}

	// Same currency always succeeds
	got, err := fx.ConvertStrict(decimal.NewFromInt(100), "TWD", "TWD")
	if err != nil || !got.Equal(decimal.RequireFromString("100.0000")) {
		t.Fatalf("same currency failed: got=%s err=%v", got, err)
	}

	// Cross-rate via USD (JPY -> USD -> TWD) succeeds
	got, err = fx.ConvertStrict(decimal.NewFromInt(1500), "JPY", "TWD")
	if err != nil || !got.Equal(decimal.RequireFromString("321.5000")) {
		t.Fatalf("JPY->TWD cross rate failed: got=%s err=%v", got, err)
	}

	// Completely missing currency MUST return ErrFXRateUnavailable, never silently 1:1
	_, err = fx.ConvertStrict(decimal.NewFromInt(100), "EUR", "TWD")
	if !errors.Is(err, ErrFXRateUnavailable) {
		t.Fatalf("expected ErrFXRateUnavailable for missing EUR/TWD rate, got %v", err)
	}
}

package ledger

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestComputeMoMChangePercent_ZeroDivisionProtection(t *testing.T) {
	// Edge case: previous == 0 MUST return nil (no NaN / Inf / panic)
	if got := ComputeMoMChangePercent(decimal.NewFromInt(1000), decimal.Zero); got != nil {
		t.Fatalf("expected nil when previous == 0, got %q", *got)
	}
	if got := ComputeMoMChangePercent(decimal.Zero, decimal.Zero); got != nil {
		t.Fatalf("expected nil when both current and previous == 0, got %q", *got)
	}

	// Normal +25.00% increase
	got := ComputeMoMChangePercent(decimal.NewFromInt(1250), decimal.NewFromInt(1000))
	if got == nil || *got != "25.00" {
		t.Fatalf("expected 25.00, got %v", got)
	}

	// -100.00% drop when current == 0 and previous > 0
	got = ComputeMoMChangePercent(decimal.Zero, decimal.NewFromInt(500))
	if got == nil || *got != "-100.00" {
		t.Fatalf("expected -100.00, got %v", got)
	}
}

func TestComputePreviousPeriod_CrossYearAndLeapYear(t *testing.T) {
	// Cross-year: 2026-01 -> 2025-12
	s := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	e := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	ps, pe := ComputePreviousPeriod(s, e)
	if ps.Format("2006-01-02") != "2025-12-01" || pe.Format("2006-01-02") != "2025-12-31" {
		t.Fatalf("cross-year prev period mismatch: %s..%s", ps.Format("2006-01-02"), pe.Format("2006-01-02"))
	}

	// Leap year: 2028-03 -> 2028-02 (29 days)
	s = time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC)
	e = time.Date(2028, 3, 31, 0, 0, 0, 0, time.UTC)
	ps, pe = ComputePreviousPeriod(s, e)
	if ps.Format("2006-01-02") != "2028-02-01" || pe.Format("2006-01-02") != "2028-02-29" {
		t.Fatalf("leap-year prev period mismatch: %s..%s", ps.Format("2006-01-02"), pe.Format("2006-01-02"))
	}
}

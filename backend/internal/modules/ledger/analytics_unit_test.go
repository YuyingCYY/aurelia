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

func TestCrossYearBoundary_AsiaTaipei(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		taipei = time.FixedZone("CST", 8*3600)
	}

	cases := []struct {
		name      string
		ts        time.Time
		wantYM    string
		wantYear  int
		wantPrevS string
		wantPrevE string
	}{
		{
			name:      "2026-12-31 23:59 Asia/Taipei stays in 2026-12",
			ts:        time.Date(2026, 12, 31, 23, 59, 0, 0, taipei),
			wantYM:    "2026-12",
			wantYear:  2026,
			wantPrevS: "2026-11-01",
			wantPrevE: "2026-11-30",
		},
		{
			name:      "2027-01-01 00:05 Asia/Taipei rolls into 2027-01 (even though UTC is still 2026-12-31 16:05)",
			ts:        time.Date(2027, 1, 1, 0, 5, 0, 0, taipei),
			wantYM:    "2027-01",
			wantYear:  2027,
			wantPrevS: "2026-12-01",
			wantPrevE: "2026-12-31",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			local := tc.ts.In(taipei)
			if gotYM := local.Format("2006-01"); gotYM != tc.wantYM {
				t.Fatalf("YYYY-MM = %s, want %s", gotYM, tc.wantYM)
			}
			if local.Year() != tc.wantYear {
				t.Fatalf("year = %d, want %d", local.Year(), tc.wantYear)
			}
			monthStart := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, time.UTC)
			monthEnd := monthStart.AddDate(0, 1, -1)
			ps, pe := ComputePreviousPeriod(monthStart, monthEnd)
			if ps.Format("2006-01-02") != tc.wantPrevS || pe.Format("2006-01-02") != tc.wantPrevE {
				t.Fatalf("prev period = %s..%s, want %s..%s",
					ps.Format("2006-01-02"), pe.Format("2006-01-02"), tc.wantPrevS, tc.wantPrevE)
			}
		})
	}
}

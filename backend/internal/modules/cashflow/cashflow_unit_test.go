package cashflow

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestResolveBillingDate_EndOfMonthAndLeapYear(t *testing.T) {
	tests := []struct {
		name  string
		year  int
		month time.Month
		day   int
		want  string
	}{
		{"31st in April aligns to 30", 2026, time.April, 31, "2026-04-30"},
		{"31st in non-leap Feb aligns to 28", 2026, time.February, 31, "2026-02-28"},
		{"31st in leap-year Feb 2028 aligns to 29", 2028, time.February, 31, "2028-02-29"},
		{"29th in non-leap Feb aligns to 28", 2026, time.February, 29, "2026-02-28"},
		{"30th in leap-year Feb 2028 aligns to 29", 2028, time.February, 30, "2028-02-29"},
		{"15th stays 15th", 2026, time.March, 15, "2026-03-15"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveBillingDate(tc.year, tc.month, tc.day).Format("2006-01-02")
			if got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestIncomeCalculationAndAdjustments(t *testing.T) {
	monthly, err := CalculateMonthlyExpectedIncome("ANNUAL", decimal.NewFromInt(1400000), decimal.NewFromInt(14))
	if err != nil || monthly.StringFixed(4) != "100000.0000" {
		t.Fatalf("annual monthly calc failed: got=%s err=%v", monthly.StringFixed(4), err)
	}

	if _, err := CalculateMonthlyExpectedIncome("ANNUAL", decimal.NewFromInt(1000000), decimal.Zero); err == nil {
		t.Fatal("expected error when annual_months == 0")
	}

	actual, err := ApplyIncomeAdjustments(monthly, []IncomeAdjustment{
		{Label: "加班費", Amount: "4200.50"},
		{Label: "事假扣薪", Amount: "-2100.25"},
	})
	if err != nil || actual.StringFixed(4) != "102100.2500" {
		t.Fatalf("adjustment calc failed: got=%s err=%v", actual.StringFixed(4), err)
	}
}

func TestComputeLoanProgress(t *testing.T) {
	rem, pct := ComputeLoanProgress(60, 12)
	if rem != 48 || pct != "20.00" {
		t.Fatalf("got rem=%d pct=%s, want 48 / 20.00", rem, pct)
	}

	rem, pct = ComputeLoanProgress(60, 65)
	if rem != 0 || pct != "100.00" {
		t.Fatalf("overpaid clamp failed: rem=%d pct=%s", rem, pct)
	}
}

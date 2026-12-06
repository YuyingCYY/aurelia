package cashflow

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

type IncomeAdjustment struct {
	Label  string `json:"label"`
	Amount string `json:"amount"`
}

// ResolveBillingDate aligns a billing_day (1..31) to the target year/month.
// If billing_day exceeds the number of days in that month (e.g., 31 in Feb/Apr/Jun/Sep/Nov),
// it clamps cleanly to the last day of the month (Feb 28 or leap-year Feb 29).
func ResolveBillingDate(year int, month time.Month, billingDay int) time.Time {
	if billingDay < 1 {
		billingDay = 1
	}
	lastDayOfMonth := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := billingDay
	if day > lastDayOfMonth {
		day = lastDayOfMonth
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// CalculateMonthlyExpectedIncome computes the default monthly salary from a profile.
// MONTHLY -> baseAmount; ANNUAL -> baseAmount / annualMonths (rounded to 4 decimals).
func CalculateMonthlyExpectedIncome(payType string, baseAmount, annualMonths decimal.Decimal) (decimal.Decimal, error) {
	switch payType {
	case "MONTHLY":
		return baseAmount.Round(4), nil
	case "ANNUAL":
		if !annualMonths.IsPositive() {
			return decimal.Zero, errors.New("annual_months must be > 0")
		}
		return baseAmount.Div(annualMonths).Round(4), nil
	default:
		return decimal.Zero, errors.New("pay_type must be MONTHLY or ANNUAL")
	}
}

// ApplyIncomeAdjustments sums expected income with signed adjustments (overtime, bonus, unpaid leave).
func ApplyIncomeAdjustments(expected decimal.Decimal, adjustments []IncomeAdjustment) (decimal.Decimal, error) {
	total := expected
	for _, adj := range adjustments {
		d, err := decimal.NewFromString(adj.Amount)
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(d)
	}
	return total.Round(4), nil
}

// ComputeLoanProgress returns (remainingInstallments, progressPercentStr).
func ComputeLoanProgress(totalInstallments, paidInstallments int32) (int32, string) {
	if totalInstallments <= 0 {
		return 0, "0.00"
	}
	remaining := totalInstallments - paidInstallments
	if remaining < 0 {
		remaining = 0
	}
	pct := decimal.NewFromInt32(paidInstallments).
		Div(decimal.NewFromInt32(totalInstallments)).
		Mul(decimal.NewFromInt(100))
	if pct.GreaterThan(decimal.NewFromInt(100)) {
		pct = decimal.NewFromInt(100)
	}
	if pct.IsNegative() {
		pct = decimal.Zero
	}
	return remaining, pct.Round(2).StringFixed(2)
}

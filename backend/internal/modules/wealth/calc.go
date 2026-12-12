package wealth

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// ErrFXRateUnavailable is returned by ConvertStrict when no direct, inverse, or USD cross FX rate exists.
var ErrFXRateUnavailable = errors.New("fx rate unavailable")

// FXTable stores currency exchange rates keyed by "BASE/QUOTE" (e.g. "USD/TWD" -> 32.15).
type FXTable map[string]decimal.Decimal

func fxKey(base, quote string) string {
	return strings.ToUpper(strings.TrimSpace(base)) + "/" + strings.ToUpper(strings.TrimSpace(quote))
}

// Convert translates amount from fromCurrency into toCurrency using direct, inverse, or USD cross rates.
// Returns (convertedAmount, true) when a conversion rate is found, or (amount, false) on fallback.
func (fx FXTable) Convert(amount decimal.Decimal, fromCurrency, toCurrency string) (decimal.Decimal, bool) {
	from := strings.ToUpper(strings.TrimSpace(fromCurrency))
	to := strings.ToUpper(strings.TrimSpace(toCurrency))
	if from == "" || to == "" || from == to {
		return amount.Round(4), true
	}

	if rate, ok := fx[fxKey(from, to)]; ok && rate.IsPositive() {
		return amount.Mul(rate).Round(4), true
	}
	if inv, ok := fx[fxKey(to, from)]; ok && inv.IsPositive() {
		return amount.Div(inv).Round(4), true
	}

	// Try USD pivot cross-rate: from -> USD -> to
	if from != "USD" && to != "USD" {
		if toUSD, ok1 := fx.Convert(amount, from, "USD"); ok1 {
			if fromUSD, ok2 := fx.Convert(toUSD, "USD", to); ok2 {
				return fromUSD.Round(4), true
			}
		}
	}

	return amount.Round(4), false
}

// ConvertStrict translates amount from fromCurrency into toCurrency and returns ErrFXRateUnavailable
// when no direct, inverse, or USD cross rate is available (never silently assuming 1:1).
func (fx FXTable) ConvertStrict(amount decimal.Decimal, fromCurrency, toCurrency string) (decimal.Decimal, error) {
	converted, ok := fx.Convert(amount, fromCurrency, toCurrency)
	if !ok {
		return decimal.Zero, fmt.Errorf("%w: %s -> %s", ErrFXRateUnavailable, strings.ToUpper(strings.TrimSpace(fromCurrency)), strings.ToUpper(strings.TrimSpace(toCurrency)))
	}
	return converted, nil
}

type AccountValue struct {
	Type     string
	Currency string
	Balance  decimal.Decimal
}

type HoldingValue struct {
	Currency    string
	MarketValue decimal.Decimal
	CostBasis   decimal.Decimal
}

type LoanValue struct {
	Currency           string
	PrincipalRemaining decimal.Decimal
}

type NetWorthBreakdown struct {
	BaseCurrency     string
	CashTotal        decimal.Decimal
	StockMarketValue decimal.Decimal
	StockCostBasis   decimal.Decimal
	LiabilitiesTotal decimal.Decimal
	NetWorth         decimal.Decimal
}

// ComputeNetWorthBreakdown aggregates multi-currency cash accounts, stock holdings, and loan liabilities
// into baseCurrency using exact decimal arithmetic.
func ComputeNetWorthBreakdown(
	baseCurrency string,
	accounts []AccountValue,
	holdings []HoldingValue,
	loans []LoanValue,
	fx FXTable,
) NetWorthBreakdown {
	base := strings.ToUpper(strings.TrimSpace(baseCurrency))
	if base == "" {
		base = "TWD"
	}

	cashTotal := decimal.Zero
	liabilitiesTotal := decimal.Zero

	for _, acc := range accounts {
		converted, _ := fx.Convert(acc.Balance, acc.Currency, base)
		switch strings.ToUpper(acc.Type) {
		case "CREDIT_CARD", "LOAN":
			if converted.IsNegative() {
				liabilitiesTotal = liabilitiesTotal.Add(converted.Abs())
			} else {
				cashTotal = cashTotal.Add(converted)
			}
		default:
			cashTotal = cashTotal.Add(converted)
		}
	}

	stockMV := decimal.Zero
	stockCost := decimal.Zero
	for _, h := range holdings {
		mv, _ := fx.Convert(h.MarketValue, h.Currency, base)
		cost, _ := fx.Convert(h.CostBasis, h.Currency, base)
		stockMV = stockMV.Add(mv)
		stockCost = stockCost.Add(cost)
	}

	for _, l := range loans {
		if !l.PrincipalRemaining.IsPositive() {
			continue
		}
		liab, _ := fx.Convert(l.PrincipalRemaining, l.Currency, base)
		liabilitiesTotal = liabilitiesTotal.Add(liab)
	}

	cashTotal = cashTotal.Round(4)
	stockMV = stockMV.Round(4)
	stockCost = stockCost.Round(4)
	liabilitiesTotal = liabilitiesTotal.Round(4)
	netWorth := cashTotal.Add(stockMV).Sub(liabilitiesTotal).Round(4)

	return NetWorthBreakdown{
		BaseCurrency:     base,
		CashTotal:        cashTotal,
		StockMarketValue: stockMV,
		StockCostBasis:   stockCost,
		LiabilitiesTotal: liabilitiesTotal,
		NetWorth:         netWorth,
	}
}

type BudgetEvaluation struct {
	UsagePercent decimal.Decimal
	Remaining    decimal.Decimal
	Status       string // OK | WARNING | EXCEEDED
}

// EvaluateBudgetStatus computes usage percentage, remaining allowance, and alert status.
func EvaluateBudgetStatus(spent, limit decimal.Decimal, alertThreshold int16) BudgetEvaluation {
	if !limit.IsPositive() {
		return BudgetEvaluation{
			UsagePercent: decimal.Zero,
			Remaining:    decimal.Zero,
			Status:       "OK",
		}
	}
	if alertThreshold <= 0 || alertThreshold > 100 {
		alertThreshold = 80
	}

	usage := spent.Div(limit).Mul(decimal.NewFromInt(100)).Round(2)
	remaining := limit.Sub(spent).Round(4)

	status := "OK"
	if spent.GreaterThanOrEqual(limit) {
		status = "EXCEEDED"
	} else if usage.GreaterThanOrEqual(decimal.NewFromInt(int64(alertThreshold))) {
		status = "WARNING"
	}

	return BudgetEvaluation{
		UsagePercent: usage,
		Remaining:    remaining,
		Status:       status,
	}
}

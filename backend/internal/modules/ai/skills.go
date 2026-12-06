package ai

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
)

const (
	ToolGetExpenseAnalytics = "get_expense_analytics"
	ToolGetCashflowOverview = "get_cashflow_overview"
	ToolGetStockPortfolio   = "get_stock_portfolio"
)

func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// RegisterCoreSkills registers the 3 read-only financial & portfolio skills on the ToolRegistry.
// All outputs are automatically scrubbed by StripPII inside ToolRegistry.Execute.
func RegisterCoreSkills(
	reg *ToolRegistry,
	analyticsSvc *ledger.AnalyticsService,
	cashflowSvc *cashflow.Service,
	portfolioSvc *portfolio.Service,
	wealthSvc *wealth.Service,
) {
	// 1. expense_analyzer -> get_expense_analytics
	reg.Register(ToolDefinition{
		Name:        ToolGetExpenseAnalytics,
		Description: "唯讀查詢使用者的月度或自訂區間花費分析，包含總支出、與前一期 MoM 比較、各類別支出佔比與 Top 標籤排行。若當月無花費則回傳 has_data: false。",
		Parameters: map[string]any{
			"type": "OBJECT",
			"properties": map[string]any{
				"year_month": map[string]any{
					"type":        "STRING",
					"description": "欲查詢的月份（YYYY-MM 格式，例如 2026-12）；留空則預設為本月。",
				},
			},
		},
	}, func(ctx context.Context, userID uuid.UUID, args map[string]any) (any, error) {
		ym := argString(args, "year_month")
		if ym == "" {
			ym = time.Now().UTC().Format("2006-01")
		}
		dto, err := analyticsSvc.GetExpenseAnalytics(ctx, userID, ym, "", "")
		if err != nil {
			return nil, err
		}
		totalDec, _ := decimal.NewFromString(dto.TotalExpense)
		hasData := totalDec.IsPositive() || len(dto.ByCategory) > 0

		categories := make([]map[string]any, 0, len(dto.ByCategory))
		for _, c := range dto.ByCategory {
			categories = append(categories, map[string]any{
				"category_name": c.CategoryName,
				"amount":        c.Amount,
				"ratio_percent": c.RatioPercent,
				"tx_count":      c.TxCount,
			})
		}
		tags := make([]map[string]any, 0, len(dto.ByTag))
		for _, t := range dto.ByTag {
			tags = append(tags, map[string]any{
				"tag_name": t.TagName,
				"amount":   t.Amount,
				"tx_count": t.TxCount,
			})
		}

		return map[string]any{
			"has_data":           hasData,
			"period":             dto.Period,
			"total_expense":      dto.TotalExpense,
			"prev_total_expense": dto.PrevTotalExpense,
			"mom_change_percent": dto.MoMChangePercent,
			"by_category":        categories,
			"top_tags":           tags,
		}, nil
	})

	// 2. cashflow_and_debt_advisor -> get_cashflow_overview
	reg.Register(ToolDefinition{
		Name:        ToolGetCashflowOverview,
		Description: "唯讀查詢使用者的月收入、固定開銷、貸款還款進度、預估淨現金流與本月預算預警狀態。",
		Parameters: map[string]any{
			"type": "OBJECT",
			"properties": map[string]any{
				"year_month": map[string]any{
					"type":        "STRING",
					"description": "欲查詢的月份（YYYY-MM 格式）；留空則預設為本月。",
				},
			},
		},
	}, func(ctx context.Context, userID uuid.UUID, args map[string]any) (any, error) {
		ym := argString(args, "year_month")
		if ym == "" {
			ym = time.Now().UTC().Format("2006-01")
		}

		incomes, err := cashflowSvc.ListMonthlyIncomes(ctx, userID, ym)
		if err != nil {
			return nil, err
		}
		recurring, err := cashflowSvc.ListRecurring(ctx, userID)
		if err != nil {
			return nil, err
		}
		budgets, err := wealthSvc.ListBudgets(ctx, userID, ym)
		if err != nil {
			return nil, err
		}

		totalIncome := decimal.Zero
		incomeItems := make([]map[string]any, 0, len(incomes))
		for _, inc := range incomes {
			act, _ := decimal.NewFromString(inc.ActualAmount)
			totalIncome = totalIncome.Add(act)
			incomeItems = append(incomeItems, map[string]any{
				"name":            inc.ProfileName,
				"currency":        inc.Currency,
				"expected_amount": inc.ExpectedAmount,
				"actual_amount":   inc.ActualAmount,
				"is_overridden":   inc.IsOverridden,
			})
		}

		totalRecurring := decimal.Zero
		activeLoans := make([]map[string]any, 0)
		activeRecurringCount := 0
		for _, r := range recurring {
			if !r.IsActive {
				continue
			}
			activeRecurringCount++
			amt, _ := decimal.NewFromString(r.Amount)
			totalRecurring = totalRecurring.Add(amt)
			if r.IsLoan {
				activeLoans = append(activeLoans, map[string]any{
					"name":                   r.Name,
					"monthly_payment":        r.Amount,
					"currency":               r.Currency,
					"paid_installments":      r.PaidInstallments,
					"remaining_installments": r.RemainingInstallments,
					"progress_percent":       r.LoanProgressPercent,
					"principal_remaining":    r.PrincipalRemaining,
					"interest_rate":          r.InterestRate,
				})
			}
		}

		budgetSummaries := make([]map[string]any, 0, len(budgets))
		for _, b := range budgets {
			budgetSummaries = append(budgetSummaries, map[string]any{
				"category_name":   b.CategoryName,
				"budget_amount":   b.Amount,
				"spent_amount":    b.SpentAmount,
				"usage_percent":   b.UsagePercent,
				"alert_threshold": b.AlertThreshold,
				"status":          b.Status,
			})
		}

		netCashflow := totalIncome.Sub(totalRecurring)
		hasData := len(incomeItems) > 0 || activeRecurringCount > 0 || len(budgetSummaries) > 0

		return map[string]any{
			"has_data":                hasData,
			"year_month":              ym,
			"total_monthly_income":    totalIncome.StringFixed(4),
			"total_recurring_expense": totalRecurring.StringFixed(4),
			"estimated_net_cashflow":  netCashflow.StringFixed(4),
			"incomes":                 incomeItems,
			"active_recurring_count":  activeRecurringCount,
			"active_loans":            activeLoans,
			"budgets":                 budgetSummaries,
		}, nil
	})

	// 3. portfolio_reviewer -> get_stock_portfolio
	reg.Register(ToolDefinition{
		Name:        ToolGetStockPortfolio,
		Description: "唯讀查詢使用者的台美股投資組合，包含個股持股數、加權平均成本、最新市值、未實現損益、報酬率、市場分佈與集中度。",
		Parameters: map[string]any{
			"type": "OBJECT",
			"properties": map[string]any{
				"market": map[string]any{
					"type":        "STRING",
					"description": "篩選市場：ALL、TW 或 US，預設為 ALL。",
				},
			},
		},
	}, func(ctx context.Context, userID uuid.UUID, args map[string]any) (any, error) {
		market := strings.ToUpper(argString(args, "market"))
		if market != "TW" && market != "US" {
			market = "ALL"
		}

		holdings, err := portfolioSvc.ListHoldings(ctx, userID, market, false)
		if err != nil {
			return nil, err
		}

		totalVal := decimal.Zero
		values := make([]decimal.Decimal, len(holdings))
		marketCounts := map[string]int{"TW": 0, "US": 0}
		for i, h := range holdings {
			marketCounts[h.Market]++
			val, _ := decimal.NewFromString(h.CostBasis)
			if h.MarketValue != nil && *h.MarketValue != "" {
				if mv, err := decimal.NewFromString(*h.MarketValue); err == nil && mv.IsPositive() {
					val = mv
				}
			}
			values[i] = val
			totalVal = totalVal.Add(val)
		}

		items := make([]map[string]any, 0, len(holdings))
		for i, h := range holdings {
			weight := "0.00"
			if totalVal.IsPositive() {
				weight = values[i].Div(totalVal).Mul(decimal.NewFromInt(100)).Round(2).StringFixed(2)
			}
			items = append(items, map[string]any{
				"symbol":          h.Symbol,
				"market":          h.Market,
				"name":            h.Name,
				"currency":        h.Currency,
				"sector":          h.Sector,
				"held_shares":     h.HeldShares,
				"avg_cost":        h.AvgCost,
				"cost_basis":      h.CostBasis,
				"latest_price":    h.LatestPrice,
				"market_value":    h.MarketValue,
				"unrealized_pnl":  h.UnrealizedPnL,
				"return_percent":  h.ReturnPercent,
				"realized_pnl":    h.RealizedPnL,
				"total_dividends": h.TotalDividends,
				"is_stale":        h.IsStale,
				"weight_percent":  weight,
			})
		}

		return map[string]any{
			"has_data":            len(items) > 0,
			"market_filter":       market,
			"holding_count":       len(items),
			"market_distribution": marketCounts,
			"holdings":            items,
		}, nil
	})
}

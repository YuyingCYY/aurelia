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
	ToolGetHoldingDetail    = "get_holding_detail"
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

		goalsOv, _ := wealthSvc.ListGoalsOverview(ctx, userID)
		goalSummaries := make([]map[string]any, 0)
		var emergencyFundInfo map[string]any
		if goalsOv != nil {
			emergencyFundInfo = map[string]any{
				"avg_monthly_savings":        goalsOv.AvgMonthlySavings,
				"recommended_emergency_fund": goalsOv.RecommendedEmergencyFund,
				"emergency_fund_months":      goalsOv.EmergencyFundMonths,
			}
			for _, g := range goalsOv.Goals {
				goalSummaries = append(goalSummaries, map[string]any{
					"name":                       g.Name,
					"category":                   g.Category,
					"target_amount":              g.TargetAmount,
					"effective_current_amount":   g.EffectiveCurrentAmount,
					"progress_percent":           g.ProgressPercent,
					"status":                     g.Status,
					"estimated_completion_month": g.EstimatedCompletionMonth,
				})
			}
		}

		netCashflow := totalIncome.Sub(totalRecurring)
		hasData := len(incomeItems) > 0 || activeRecurringCount > 0 || len(budgetSummaries) > 0 || len(goalSummaries) > 0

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
			"financial_goals":         goalSummaries,
			"emergency_fund_summary":  emergencyFundInfo,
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

	// 4. stock_intel_brief -> get_holding_detail
	reg.Register(ToolDefinition{
		Name:        ToolGetHoldingDetail,
		Description: "唯讀查詢使用者特定單一個股（如 2330.TW、AAPL）的持倉均價、持股數、未實現損益、已領股利與近期交易明細，可搭配 Google Search Grounding 產出個股新聞與財報情報簡報。",
		Parameters: map[string]any{
			"type": "OBJECT",
			"properties": map[string]any{
				"symbol": map[string]any{
					"type":        "STRING",
					"description": "股票代碼，例如 2330.TW、0050.TW、AAPL、NVDA。",
				},
			},
			"required": []string{"symbol"},
		},
	}, func(ctx context.Context, userID uuid.UUID, args map[string]any) (any, error) {
		symbol := strings.ToUpper(argString(args, "symbol"))
		if symbol == "" {
			return map[string]any{
				"has_holding": false,
				"message":     "symbol is required",
			}, nil
		}

		detail, err := portfolioSvc.GetHoldingDetail(ctx, userID, symbol)
		if err != nil {
			// User does not currently hold this symbol -> return clean empty structure
			return map[string]any{
				"has_holding": false,
				"symbol":      symbol,
				"message":     "使用者目前未持有此標的，請僅就公開市場資訊提供客觀概覽。",
			}, nil
		}

		recentTxs := make([]map[string]any, 0, len(detail.Transactions))
		for i := len(detail.Transactions) - 1; i >= 0 && len(recentTxs) < 10; i-- {
			tx := detail.Transactions[i]
			recentTxs = append(recentTxs, map[string]any{
				"action":       tx.Action,
				"shares":       tx.Shares,
				"price":        tx.Price,
				"total_amount": tx.TotalAmount,
				"currency":     tx.Currency,
				"tx_date":      tx.TxDate,
			})
		}

		return map[string]any{
			"has_holding":         true,
			"symbol":              detail.Holding.Symbol,
			"market":              detail.Holding.Market,
			"name":                detail.Holding.Name,
			"currency":            detail.Holding.Currency,
			"sector":              detail.Holding.Sector,
			"held_shares":         detail.Holding.HeldShares,
			"avg_cost":            detail.Holding.AvgCost,
			"cost_basis":          detail.Holding.CostBasis,
			"latest_price":        detail.Holding.LatestPrice,
			"market_value":        detail.Holding.MarketValue,
			"unrealized_pnl":      detail.Holding.UnrealizedPnL,
			"return_percent":      detail.Holding.ReturnPercent,
			"realized_pnl":        detail.Holding.RealizedPnL,
			"total_dividends":     detail.Holding.TotalDividends,
			"is_stale":            detail.Holding.IsStale,
			"recent_transactions": recentTxs,
		}, nil
	})
}

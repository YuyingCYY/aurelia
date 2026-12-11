package wealth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type AnnualMonthPoint struct {
	YearMonth          string  `json:"year_month"`
	Month              int     `json:"month"`
	Income             string  `json:"income"`
	Expense            string  `json:"expense"`
	NetSavings         string  `json:"net_savings"`
	SavingsRatePercent *string `json:"savings_rate_percent"`
}

type AnnualCategorySlice struct {
	CategoryName string `json:"category_name"`
	Amount       string `json:"amount"`
	RatioPercent string `json:"ratio_percent"`
	TxCount      int64  `json:"tx_count"`
}

type AnnualTripsSummary struct {
	TripCount       int    `json:"trip_count"`
	TotalMyShare    string `json:"total_my_share"`
	TotalGroupSpend string `json:"total_group_spend"`
}

type AnnualStocksSummary struct {
	TradeCount    int64  `json:"trade_count"`
	BuyTotal      string `json:"buy_total"`
	SellTotal     string `json:"sell_total"`
	DividendTotal string `json:"dividend_total"`
}

type AnnualReportDTO struct {
	Year               int                   `json:"year"`
	BaseCurrency       string                `json:"base_currency"`
	TotalIncome        string                `json:"total_income"`
	TotalExpense       string                `json:"total_expense"`
	NetSavings         string                `json:"net_savings"`
	SavingsRatePercent *string               `json:"savings_rate_percent"`
	Monthly            []AnnualMonthPoint    `json:"monthly"`
	TopCategories      []AnnualCategorySlice `json:"top_categories"`
	Trips              AnnualTripsSummary    `json:"trips"`
	Stocks             AnnualStocksSummary   `json:"stocks"`
}

func computeSavingsRate(income, netSavings decimal.Decimal) *string {
	if !income.IsPositive() {
		return nil
	}
	rate := netSavings.Div(income).Mul(decimal.NewFromInt(100)).Round(2).StringFixed(2)
	return &rate
}

func (s *Service) GetAnnualReport(ctx context.Context, userID uuid.UUID, year int) (*AnnualReportDTO, error) {
	if year == 0 {
		year = time.Now().Year()
	}
	if year < 2000 || year > 2100 {
		return nil, fmt.Errorf("%w: year must be between 2000 and 2100", ErrInvalidInput)
	}

	baseCurrency := "TWD"
	if u, err := s.q.GetUserByID(ctx, userID); err == nil && len(strings.TrimSpace(u.BaseCurrency)) == 3 {
		baseCurrency = strings.ToUpper(strings.TrimSpace(u.BaseCurrency))
	}

	startDate := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)

	// 1. Monthly Income & Expense (strictly excluding TRANSFER)
	monthIncome := make(map[int]decimal.Decimal, 12)
	monthExpense := make(map[int]decimal.Decimal, 12)

	rows, err := s.pool.Query(ctx, `
		SELECT EXTRACT(MONTH FROM tx_date)::int AS m,
		       type,
		       COALESCE(SUM(base_amount), 0) AS total
		FROM transactions
		WHERE user_id = $1
		  AND tx_date >= $2 AND tx_date <= $3
		  AND type IN ('INCOME', 'EXPENSE')
		GROUP BY m, type
	`, userID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("query annual monthly cashflow: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var m int
		var txType string
		var total decimal.Decimal
		if err := rows.Scan(&m, &txType, &total); err != nil {
			return nil, err
		}
		if txType == "INCOME" {
			monthIncome[m] = monthIncome[m].Add(total)
		} else if txType == "EXPENSE" {
			monthExpense[m] = monthExpense[m].Add(total)
		}
	}

	totalIncome := decimal.Zero
	totalExpense := decimal.Zero
	monthly := make([]AnnualMonthPoint, 0, 12)
	for m := 1; m <= 12; m++ {
		inc := monthIncome[m].Round(4)
		exp := monthExpense[m].Round(4)
		net := inc.Sub(exp).Round(4)
		totalIncome = totalIncome.Add(inc)
		totalExpense = totalExpense.Add(exp)

		monthly = append(monthly, AnnualMonthPoint{
			YearMonth:          fmt.Sprintf("%04d-%02d", year, m),
			Month:              m,
			Income:             inc.StringFixed(4),
			Expense:            exp.StringFixed(4),
			NetSavings:         net.StringFixed(4),
			SavingsRatePercent: computeSavingsRate(inc, net),
		})
	}

	netSavings := totalIncome.Sub(totalExpense).Round(4)

	// 2. Top 8 Expense Categories for the year
	catRows, err := s.pool.Query(ctx, `
		SELECT COALESCE(c.name, '未分類') AS category_name,
		       COALESCE(SUM(t.base_amount), 0) AS amount,
		       COUNT(*)::bigint AS tx_count
		FROM transactions t
		LEFT JOIN categories c ON c.id = t.category_id
		WHERE t.user_id = $1
		  AND t.type = 'EXPENSE'
		  AND t.tx_date >= $2 AND t.tx_date <= $3
		GROUP BY COALESCE(c.name, '未分類')
		ORDER BY amount DESC
		LIMIT 8
	`, userID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("query annual top categories: %w", err)
	}
	defer catRows.Close()

	topCategories := make([]AnnualCategorySlice, 0)
	for catRows.Next() {
		var name string
		var amt decimal.Decimal
		var cnt int64
		if err := catRows.Scan(&name, &amt, &cnt); err != nil {
			return nil, err
		}
		ratio := "0.00"
		if totalExpense.IsPositive() {
			ratio = amt.Div(totalExpense).Mul(decimal.NewFromInt(100)).Round(2).StringFixed(2)
		}
		topCategories = append(topCategories, AnnualCategorySlice{
			CategoryName: name,
			Amount:       amt.Round(4).StringFixed(4),
			RatioPercent: ratio,
			TxCount:      cnt,
		})
	}

	// 3. Annual Group Trips summary (my_share & group spend for trips in this year)
	var tripCount int
	var tripMyShare, tripGroupSpend decimal.Decimal
	if err := s.pool.QueryRow(ctx, `
		WITH year_trips AS (
			SELECT id
			FROM trips
			WHERE user_id = $1
			  AND (
				(start_date IS NOT NULL AND EXTRACT(YEAR FROM start_date)::int = $2)
				OR (end_date IS NOT NULL AND EXTRACT(YEAR FROM end_date)::int = $2)
				OR (start_date IS NULL AND end_date IS NULL AND EXTRACT(YEAR FROM created_at)::int = $2)
			  )
		)
		SELECT
			(SELECT COUNT(*)::int FROM year_trips),
			COALESCE((
				SELECT SUM(s.share_amount)
				FROM trip_expense_shares s
				JOIN trip_participants p ON p.id = s.participant_id AND p.is_me = TRUE
				WHERE p.trip_id IN (SELECT id FROM year_trips)
			), 0),
			COALESCE((
				SELECT SUM(e.base_amount)
				FROM trip_expenses e
				WHERE e.trip_id IN (SELECT id FROM year_trips)
			), 0)
	`, userID, year).Scan(&tripCount, &tripMyShare, &tripGroupSpend); err != nil {
		tripCount = 0
		tripMyShare = decimal.Zero
		tripGroupSpend = decimal.Zero
	}

	// 4. Annual Stock Activity summary
	var tradeCount int64
	var buyTotal, sellTotal, dividendTotal decimal.Decimal
	if err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::bigint,
			COALESCE(SUM(CASE WHEN action = 'BUY' THEN total_amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN action = 'SELL' THEN total_amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN action = 'DIVIDEND' THEN total_amount ELSE 0 END), 0)
		FROM stock_transactions
		WHERE user_id = $1
		  AND tx_date >= $2 AND tx_date <= $3
	`, userID, startDate, endDate).Scan(&tradeCount, &buyTotal, &sellTotal, &dividendTotal); err != nil {
		tradeCount = 0
		buyTotal = decimal.Zero
		sellTotal = decimal.Zero
		dividendTotal = decimal.Zero
	}

	return &AnnualReportDTO{
		Year:               year,
		BaseCurrency:       baseCurrency,
		TotalIncome:        totalIncome.Round(4).StringFixed(4),
		TotalExpense:       totalExpense.Round(4).StringFixed(4),
		NetSavings:         netSavings.StringFixed(4),
		SavingsRatePercent: computeSavingsRate(totalIncome, netSavings),
		Monthly:            monthly,
		TopCategories:      topCategories,
		Trips: AnnualTripsSummary{
			TripCount:       tripCount,
			TotalMyShare:    tripMyShare.Round(4).StringFixed(4),
			TotalGroupSpend: tripGroupSpend.Round(4).StringFixed(4),
		},
		Stocks: AnnualStocksSummary{
			TradeCount:    tradeCount,
			BuyTotal:      buyTotal.Round(4).StringFixed(4),
			SellTotal:     sellTotal.Round(4).StringFixed(4),
			DividendTotal: dividendTotal.Round(4).StringFixed(4),
		},
	}, nil
}

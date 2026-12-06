package ledger

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
)

type AnalyticsPeriod struct {
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	PrevStartDate string `json:"prev_start_date"`
	PrevEndDate   string `json:"prev_end_date"`
	Granularity   string `json:"granularity"` // "DAILY" or "MONTHLY"
}

type CategoryBreakdownDTO struct {
	CategoryID   *uuid.UUID `json:"category_id,omitempty"`
	CategoryName string     `json:"category_name"`
	Color        string     `json:"color"`
	Amount       string     `json:"amount"`
	RatioPercent string     `json:"ratio_percent"`
	TxCount      int64      `json:"tx_count"`
}

type TagBreakdownDTO struct {
	TagID   uuid.UUID `json:"tag_id"`
	TagName string    `json:"tag_name"`
	Color   string    `json:"color"`
	Amount  string    `json:"amount"`
	TxCount int64     `json:"tx_count"`
}

type TrendPointDTO struct {
	Bucket string `json:"bucket"`
	Amount string `json:"amount"`
}

type ExpenseAnalyticsDTO struct {
	Period           AnalyticsPeriod        `json:"period"`
	TotalExpense     string                 `json:"total_expense"`
	PrevTotalExpense string                 `json:"prev_total_expense"`
	MoMChangePercent *string                `json:"mom_change_percent"`
	ByCategory       []CategoryBreakdownDTO `json:"by_category"`
	ByTag            []TagBreakdownDTO      `json:"by_tag"`
	Trend            []TrendPointDTO        `json:"trend"`
}

type AnalyticsService struct {
	q   *sqlc.Queries
	now func() time.Time
}

func NewAnalyticsService(pool *pgxpool.Pool) *AnalyticsService {
	return &AnalyticsService{
		q:   sqlc.New(pool),
		now: time.Now,
	}
}

// ComputeMoMChangePercent calculates ((current - previous) / previous) * 100.
// Returns nil when previous == 0 to strictly prevent divide-by-zero / NaN / Inf.
func ComputeMoMChangePercent(current, previous decimal.Decimal) *string {
	if previous.IsZero() {
		return nil
	}
	pct := current.Sub(previous).
		Div(previous).
		Mul(decimal.NewFromInt(100)).
		Round(2).
		StringFixed(2)
	return &pct
}

// ComputePreviousPeriod returns the preceding calendar month for full-month ranges,
// or an equal-length preceding window for custom ranges.
func ComputePreviousPeriod(start, end time.Time) (prevStart, prevEnd time.Time) {
	isFullSingleMonth := start.Day() == 1 &&
		start.Year() == end.Year() &&
		start.Month() == end.Month() &&
		end.AddDate(0, 0, 1).Day() == 1

	if isFullSingleMonth {
		prevStart = start.AddDate(0, -1, 0)
		prevEnd = start.AddDate(0, 0, -1)
		return prevStart, prevEnd
	}

	days := int(end.Sub(start).Hours()/24) + 1
	prevEnd = start.AddDate(0, 0, -1)
	prevStart = prevEnd.AddDate(0, 0, -(days - 1))
	return prevStart, prevEnd
}

func (s *AnalyticsService) GetExpenseAnalytics(ctx context.Context, userID uuid.UUID, yearMonth, startStr, endStr string) (*ExpenseAnalyticsDTO, error) {
	startPtr, endPtr, err := ParseDateRange(yearMonth, startStr, endStr)
	if err != nil {
		return nil, err
	}

	var start, end time.Time
	if startPtr == nil && endPtr == nil {
		n := s.now().UTC()
		start = time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 1, -1)
	} else if startPtr != nil && endPtr == nil {
		start = *startPtr
		end = s.now().UTC()
		if start.After(end) {
			end = start
		}
	} else if startPtr == nil && endPtr != nil {
		end = *endPtr
		start = time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, time.UTC)
	} else {
		start = *startPtr
		end = *endPtr
	}

	prevStart, prevEnd := ComputePreviousPeriod(start, end)
	spanDays := int(end.Sub(start).Hours()/24) + 1
	granularity := "DAILY"
	if spanDays > 62 {
		granularity = "MONTHLY"
	}

	curStartDate := pgtype.Date{Time: start, Valid: true}
	curEndDate := pgtype.Date{Time: end, Valid: true}
	prevStartDate := pgtype.Date{Time: prevStart, Valid: true}
	prevEndDate := pgtype.Date{Time: prevEnd, Valid: true}

	totalExpense, err := s.q.SumExpenseInRange(ctx, sqlc.SumExpenseInRangeParams{
		UserID:   userID,
		TxDate:   curStartDate,
		TxDate_2: curEndDate,
	})
	if err != nil {
		return nil, fmt.Errorf("sum current expense: %w", err)
	}

	prevTotalExpense, err := s.q.SumExpenseInRange(ctx, sqlc.SumExpenseInRangeParams{
		UserID:   userID,
		TxDate:   prevStartDate,
		TxDate_2: prevEndDate,
	})
	if err != nil {
		return nil, fmt.Errorf("sum previous expense: %w", err)
	}

	catRows, err := s.q.ExpenseBreakdownByCategory(ctx, sqlc.ExpenseBreakdownByCategoryParams{
		UserID:   userID,
		TxDate:   curStartDate,
		TxDate_2: curEndDate,
	})
	if err != nil {
		return nil, fmt.Errorf("category breakdown: %w", err)
	}

	byCategory := make([]CategoryBreakdownDTO, 0, len(catRows))
	hundred := decimal.NewFromInt(100)
	for _, r := range catRows {
		ratio := "0.00"
		if totalExpense.IsPositive() {
			ratio = r.TotalAmount.Div(totalExpense).Mul(hundred).Round(2).StringFixed(2)
		}
		byCategory = append(byCategory, CategoryBreakdownDTO{
			CategoryID:   fromNullUUID(r.CategoryID),
			CategoryName: r.CategoryName,
			Color:        r.Color,
			Amount:       r.TotalAmount.StringFixed(4),
			RatioPercent: ratio,
			TxCount:      r.TxCount,
		})
	}

	tagRows, err := s.q.ExpenseTopTags(ctx, sqlc.ExpenseTopTagsParams{
		UserID:   userID,
		TxDate:   curStartDate,
		TxDate_2: curEndDate,
	})
	if err != nil {
		return nil, fmt.Errorf("top tags: %w", err)
	}

	byTag := make([]TagBreakdownDTO, 0, len(tagRows))
	for _, r := range tagRows {
		byTag = append(byTag, TagBreakdownDTO{
			TagID:   r.TagID,
			TagName: r.TagName,
			Color:   r.Color,
			Amount:  r.TotalAmount.StringFixed(4),
			TxCount: r.TxCount,
		})
	}

	trend := make([]TrendPointDTO, 0)
	if granularity == "MONTHLY" {
		mRows, err := s.q.ExpenseMonthlyTrend(ctx, sqlc.ExpenseMonthlyTrendParams{
			UserID:   userID,
			TxDate:   curStartDate,
			TxDate_2: curEndDate,
		})
		if err != nil {
			return nil, fmt.Errorf("monthly trend: %w", err)
		}
		for _, r := range mRows {
			trend = append(trend, TrendPointDTO{Bucket: r.Bucket, Amount: r.TotalAmount.StringFixed(4)})
		}
	} else {
		dRows, err := s.q.ExpenseDailyTrend(ctx, sqlc.ExpenseDailyTrendParams{
			UserID:   userID,
			TxDate:   curStartDate,
			TxDate_2: curEndDate,
		})
		if err != nil {
			return nil, fmt.Errorf("daily trend: %w", err)
		}
		for _, r := range dRows {
			trend = append(trend, TrendPointDTO{Bucket: r.Bucket, Amount: r.TotalAmount.StringFixed(4)})
		}
	}

	return &ExpenseAnalyticsDTO{
		Period: AnalyticsPeriod{
			StartDate:     start.Format("2006-01-02"),
			EndDate:       end.Format("2006-01-02"),
			PrevStartDate: prevStart.Format("2006-01-02"),
			PrevEndDate:   prevEnd.Format("2006-01-02"),
			Granularity:   granularity,
		},
		TotalExpense:     totalExpense.StringFixed(4),
		PrevTotalExpense: prevTotalExpense.StringFixed(4),
		MoMChangePercent: ComputeMoMChangePercent(totalExpense, prevTotalExpense),
		ByCategory:       byCategory,
		ByTag:            byTag,
		Trend:            trend,
	}, nil
}

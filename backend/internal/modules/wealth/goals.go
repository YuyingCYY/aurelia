package wealth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
)

var validGoalCategories = map[string]bool{
	"EMERGENCY_FUND": true,
	"SAVINGS":        true,
	"HOUSE":          true,
	"RETIREMENT":     true,
	"TRAVEL":         true,
	"OTHER":          true,
}

type GoalProjection struct {
	ProgressPercent          decimal.Decimal
	RemainingAmount          decimal.Decimal
	Status                   string // ACHIEVED | ON_TRACK | STALLED
	EstimatedMonthsToGoal    *int
	EstimatedCompletionMonth string
}

// EvaluateGoalProgress computes completion percentage, remaining gap, and projected completion month.
// Strictly protects against divide-by-zero when avgMonthlySavings <= 0.
func EvaluateGoalProgress(current, target, avgMonthlySavings decimal.Decimal, now time.Time) GoalProjection {
	if !target.IsPositive() {
		zero := 0
		return GoalProjection{
			ProgressPercent:          decimal.NewFromInt(100),
			RemainingAmount:          decimal.Zero,
			Status:                   "ACHIEVED",
			EstimatedMonthsToGoal:    &zero,
			EstimatedCompletionMonth: "已達成",
		}
	}
	if current.IsNegative() {
		current = decimal.Zero
	}

	if current.GreaterThanOrEqual(target) {
		zero := 0
		return GoalProjection{
			ProgressPercent:          decimal.NewFromInt(100),
			RemainingAmount:          decimal.Zero,
			Status:                   "ACHIEVED",
			EstimatedMonthsToGoal:    &zero,
			EstimatedCompletionMonth: "已達成",
		}
	}

	pct := current.Div(target).Mul(decimal.NewFromInt(100)).Round(2)
	if pct.GreaterThan(decimal.NewFromInt(100)) {
		pct = decimal.NewFromInt(100)
	}
	remaining := target.Sub(current).Round(4)

	if !avgMonthlySavings.IsPositive() {
		return GoalProjection{
			ProgressPercent:          pct,
			RemainingAmount:          remaining,
			Status:                   "STALLED",
			EstimatedMonthsToGoal:    nil,
			EstimatedCompletionMonth: "無法預估達標",
		}
	}

	monthsDec := remaining.Div(avgMonthlySavings).Ceil()
	months := int(monthsDec.IntPart())
	if months < 1 {
		months = 1
	}
	completionMonth := now.UTC().AddDate(0, months, 0).Format("2006-01")

	return GoalProjection{
		ProgressPercent:          pct,
		RemainingAmount:          remaining,
		Status:                   "ON_TRACK",
		EstimatedMonthsToGoal:    &months,
		EstimatedCompletionMonth: completionMonth,
	}
}

type FinancialGoalDTO struct {
	ID                       uuid.UUID  `json:"id"`
	Name                     string     `json:"name"`
	Category                 string     `json:"category"`
	TargetAmount             string     `json:"target_amount"`
	CurrentAmount            string     `json:"current_amount"`
	EffectiveCurrentAmount   string     `json:"effective_current_amount"`
	LinkedAccountID          *uuid.UUID `json:"linked_account_id,omitempty"`
	LinkedAccountName        string     `json:"linked_account_name,omitempty"`
	Currency                 string     `json:"currency"`
	TargetDate               *string    `json:"target_date,omitempty"`
	ProgressPercent          string     `json:"progress_percent"`
	RemainingAmount          string     `json:"remaining_amount"`
	Status                   string     `json:"status"` // ACHIEVED | ON_TRACK | STALLED
	EstimatedMonthsToGoal    *int       `json:"estimated_months_to_goal"`
	EstimatedCompletionMonth string     `json:"estimated_completion_month"`
}

type GoalsOverviewDTO struct {
	AvgMonthlyIncome         string             `json:"avg_monthly_income"`
	AvgMonthlyExpense        string             `json:"avg_monthly_expense"`
	AvgMonthlySavings        string             `json:"avg_monthly_savings"`
	RecommendedEmergencyFund string             `json:"recommended_emergency_fund"`
	EmergencyFundMonths      string             `json:"emergency_fund_months"`
	Goals                    []FinancialGoalDTO `json:"goals"`
}

type UpsertGoalInput struct {
	Name            string
	Category        string
	TargetAmount    string
	CurrentAmount   string
	LinkedAccountID *uuid.UUID
	Currency        string
	TargetDate      string
}

func (s *Service) compute3MonthCashflowAverages(ctx context.Context, userID uuid.UUID, now time.Time) (avgInc, avgExp, avgSav decimal.Decimal, err error) {
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := end.AddDate(0, -3, 0)

	rows, err := s.q.SumCashflowByTypeInRange(ctx, sqlc.SumCashflowByTypeInRangeParams{
		UserID:   userID,
		TxDate:   pgtype.Date{Time: start, Valid: true},
		TxDate_2: pgtype.Date{Time: end, Valid: true},
	})
	if err != nil {
		return decimal.Zero, decimal.Zero, decimal.Zero, fmt.Errorf("sum 3-month cashflow: %w", err)
	}

	totInc := decimal.Zero
	totExp := decimal.Zero
	for _, r := range rows {
		switch r.Type {
		case "INCOME":
			totInc = r.TotalAmount
		case "EXPENSE":
			totExp = r.TotalAmount
		}
	}

	three := decimal.NewFromInt(3)
	avgInc = totInc.Div(three).Round(4)
	avgExp = totExp.Div(three).Round(4)
	avgSav = avgInc.Sub(avgExp).Round(4)
	return avgInc, avgExp, avgSav, nil
}

func (s *Service) ListGoalsOverview(ctx context.Context, userID uuid.UUID) (*GoalsOverviewDTO, error) {
	now := time.Now().UTC()
	avgInc, avgExp, avgSav, err := s.compute3MonthCashflowAverages(ctx, userID, now)
	if err != nil {
		return nil, err
	}

	accounts, err := s.metaSvc.ListAccounts(ctx, userID, false)
	if err != nil {
		return nil, fmt.Errorf("list accounts for goals: %w", err)
	}
	accBalByID := make(map[uuid.UUID]decimal.Decimal, len(accounts))
	accNameByID := make(map[uuid.UUID]string, len(accounts))
	liquidCash := decimal.Zero
	for _, a := range accounts {
		bal, _ := decimal.NewFromString(a.CurrentBalance)
		accBalByID[a.ID] = bal
		accNameByID[a.ID] = a.Name
		if (a.Type == "CASH" || a.Type == "BANK") && bal.IsPositive() {
			liquidCash = liquidCash.Add(bal)
		}
	}

	rows, err := s.q.ListFinancialGoalsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list financial goals: %w", err)
	}

	goals := make([]FinancialGoalDTO, 0, len(rows))
	for _, r := range rows {
		effective := r.CurrentAmount
		var linkedID *uuid.UUID
		linkedName := ""
		if r.LinkedAccountID.Valid {
			id := r.LinkedAccountID.UUID
			linkedID = &id
			linkedName = accNameByID[id]
			if bal, ok := accBalByID[id]; ok {
				if bal.IsPositive() {
					effective = bal
				} else {
					effective = decimal.Zero
				}
			}
		}

		proj := EvaluateGoalProgress(effective, r.TargetAmount, avgSav, now)
		var targetDatePtr *string
		if r.TargetDate.Valid {
			d := r.TargetDate.Time.Format("2006-01-02")
			targetDatePtr = &d
		}
		goals = append(goals, FinancialGoalDTO{
			ID:                       r.ID,
			Name:                     r.Name,
			Category:                 r.Category,
			TargetAmount:             r.TargetAmount.StringFixed(4),
			CurrentAmount:            r.CurrentAmount.StringFixed(4),
			EffectiveCurrentAmount:   effective.StringFixed(4),
			LinkedAccountID:          linkedID,
			LinkedAccountName:        linkedName,
			Currency:                 strings.TrimSpace(r.Currency),
			TargetDate:               targetDatePtr,
			ProgressPercent:          proj.ProgressPercent.StringFixed(2),
			RemainingAmount:          proj.RemainingAmount.StringFixed(4),
			Status:                   proj.Status,
			EstimatedMonthsToGoal:    proj.EstimatedMonthsToGoal,
			EstimatedCompletionMonth: proj.EstimatedCompletionMonth,
		})
	}

	recommendedEmergency := avgExp.Mul(decimal.NewFromInt(6)).Round(4)
	efMonths := decimal.Zero
	if avgExp.IsPositive() {
		efMonths = liquidCash.Div(avgExp).Round(1)
	}

	return &GoalsOverviewDTO{
		AvgMonthlyIncome:         avgInc.StringFixed(4),
		AvgMonthlyExpense:        avgExp.StringFixed(4),
		AvgMonthlySavings:        avgSav.StringFixed(4),
		RecommendedEmergencyFund: recommendedEmergency.StringFixed(4),
		EmergencyFundMonths:      efMonths.StringFixed(1),
		Goals:                    goals,
	}, nil
}

func parseGoalInput(in UpsertGoalInput) (
	name, category, currency string,
	target, current decimal.Decimal,
	linked uuid.NullUUID,
	targetDate pgtype.Date,
	err error,
) {
	name = strings.TrimSpace(in.Name)
	if name == "" {
		err = fmt.Errorf("%w: name is required", ErrInvalidInput)
		return
	}
	category = strings.ToUpper(strings.TrimSpace(in.Category))
	if category == "" {
		category = "SAVINGS"
	}
	if !validGoalCategories[category] {
		err = fmt.Errorf("%w: invalid goal category", ErrInvalidInput)
		return
	}
	target, err = decimal.NewFromString(strings.TrimSpace(in.TargetAmount))
	if err != nil || !target.IsPositive() {
		err = fmt.Errorf("%w: target_amount must be positive", ErrInvalidInput)
		return
	}
	if strings.TrimSpace(in.CurrentAmount) == "" {
		current = decimal.Zero
	} else {
		current, err = decimal.NewFromString(strings.TrimSpace(in.CurrentAmount))
		if err != nil || current.IsNegative() {
			err = fmt.Errorf("%w: current_amount must be non-negative", ErrInvalidInput)
			return
		}
	}
	currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "TWD"
	}
	if len(currency) != 3 {
		err = fmt.Errorf("%w: currency must be 3-letter ISO code", ErrInvalidInput)
		return
	}
	if in.LinkedAccountID != nil {
		linked = uuid.NullUUID{UUID: *in.LinkedAccountID, Valid: true}
	}
	if strings.TrimSpace(in.TargetDate) != "" {
		t, parseErr := time.Parse("2006-01-02", strings.TrimSpace(in.TargetDate))
		if parseErr != nil {
			err = fmt.Errorf("%w: target_date must be YYYY-MM-DD", ErrInvalidInput)
			return
		}
		targetDate = pgtype.Date{Time: t, Valid: true}
	}
	return
}

func (s *Service) CreateGoal(ctx context.Context, userID uuid.UUID, in UpsertGoalInput) (*FinancialGoalDTO, error) {
	name, cat, curr, target, current, linked, targetDate, err := parseGoalInput(in)
	if err != nil {
		return nil, err
	}
	row, err := s.q.CreateFinancialGoal(ctx, sqlc.CreateFinancialGoalParams{
		ID:              uuid.New(),
		UserID:          userID,
		Name:            name,
		Category:        cat,
		TargetAmount:    target,
		CurrentAmount:   current,
		LinkedAccountID: linked,
		Currency:        curr,
		TargetDate:      targetDate,
	})
	if err != nil {
		return nil, fmt.Errorf("create financial goal: %w", err)
	}
	return s.findGoalDTO(ctx, userID, row.ID)
}

func (s *Service) UpdateGoal(ctx context.Context, userID, id uuid.UUID, in UpsertGoalInput) (*FinancialGoalDTO, error) {
	name, cat, curr, target, current, linked, targetDate, err := parseGoalInput(in)
	if err != nil {
		return nil, err
	}
	row, err := s.q.UpdateFinancialGoalByUserAndID(ctx, sqlc.UpdateFinancialGoalByUserAndIDParams{
		ID:              id,
		UserID:          userID,
		Name:            name,
		Category:        cat,
		TargetAmount:    target,
		CurrentAmount:   current,
		LinkedAccountID: linked,
		Currency:        curr,
		TargetDate:      targetDate,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update financial goal: %w", err)
	}
	return s.findGoalDTO(ctx, userID, row.ID)
}

func (s *Service) DeleteGoal(ctx context.Context, userID, id uuid.UUID) error {
	affected, err := s.q.DeleteFinancialGoalByUserAndID(ctx, sqlc.DeleteFinancialGoalByUserAndIDParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete financial goal: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) findGoalDTO(ctx context.Context, userID, id uuid.UUID) (*FinancialGoalDTO, error) {
	ov, err := s.ListGoalsOverview(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, g := range ov.Goals {
		if g.ID == id {
			return &g, nil
		}
	}
	return nil, ErrNotFound
}

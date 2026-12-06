package cashflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrInvalidInput = errors.New("invalid input")
)

var validFrequencies = map[string]bool{
	"MONTHLY":   true,
	"QUARTERLY": true,
	"YEARLY":    true,
}

type RecurringRuleDTO struct {
	ID                    uuid.UUID  `json:"id"`
	AccountID             *uuid.UUID `json:"account_id,omitempty"`
	CategoryID            *uuid.UUID `json:"category_id,omitempty"`
	Name                  string     `json:"name"`
	Amount                string     `json:"amount"`
	Currency              string     `json:"currency"`
	Frequency             string     `json:"frequency"`
	BillingDay            int16      `json:"billing_day"`
	StartDate             string     `json:"start_date"`
	EndDate               *string    `json:"end_date,omitempty"`
	IsLoan                bool       `json:"is_loan"`
	TotalInstallments     *int32     `json:"total_installments,omitempty"`
	PaidInstallments      int32      `json:"paid_installments"`
	RemainingInstallments int32      `json:"remaining_installments"`
	LoanProgressPercent   string     `json:"loan_progress_percent"`
	PrincipalRemaining    *string    `json:"principal_remaining,omitempty"`
	InterestRate          *string    `json:"interest_rate,omitempty"`
	IsActive              bool       `json:"is_active"`
	LastGeneratedMonth    *string    `json:"last_generated_month,omitempty"`
}

type UpsertRecurringInput struct {
	AccountID          *uuid.UUID
	CategoryID         *uuid.UUID
	Name               string
	Amount             string
	Currency           string
	Frequency          string
	BillingDay         int16
	StartDate          string
	EndDate            string
	IsLoan             bool
	TotalInstallments  *int32
	PaidInstallments   int32
	PrincipalRemaining string
	InterestRate       string
	IsActive           bool
}

type IncomeProfileDTO struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	PayType         string    `json:"pay_type"`
	BaseAmount      string    `json:"base_amount"`
	AnnualMonths    string    `json:"annual_months"`
	ExpectedMonthly string    `json:"expected_monthly"`
	PayDay          int16     `json:"pay_day"`
	Currency        string    `json:"currency"`
	IsActive        bool      `json:"is_active"`
}

type UpsertIncomeProfileInput struct {
	Name         string
	PayType      string
	BaseAmount   string
	AnnualMonths string
	PayDay       int16
	Currency     string
	IsActive     bool
}

type MonthlyIncomeDTO struct {
	ID              *uuid.UUID         `json:"id,omitempty"`
	IncomeProfileID uuid.UUID          `json:"income_profile_id"`
	ProfileName     string             `json:"profile_name"`
	Currency        string             `json:"currency"`
	YearMonth       string             `json:"year_month"`
	ExpectedAmount  string             `json:"expected_amount"`
	ActualAmount    string             `json:"actual_amount"`
	Adjustments     []IncomeAdjustment `json:"adjustments"`
	Note            string             `json:"note"`
	IsOverridden    bool               `json:"is_overridden"`
}

type OverrideMonthlyIncomeInput struct {
	IncomeProfileID uuid.UUID
	Adjustments     []IncomeAdjustment
	ActualAmount    string // optional explicit override; if empty, computed from expected + adjustments
	Note            string
}

type Service struct {
	q *sqlc.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{q: sqlc.New(pool)}
}

// --- Recurring Rules ---

func (s *Service) ListRecurring(ctx context.Context, userID uuid.UUID) ([]RecurringRuleDTO, error) {
	rows, err := s.q.ListRecurringRulesByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list recurring rules: %w", err)
	}
	res := make([]RecurringRuleDTO, 0, len(rows))
	for _, r := range rows {
		res = append(res, toRecurringDTO(r))
	}
	return res, nil
}

func (s *Service) parseRecurring(in UpsertRecurringInput) (
	name string,
	amount decimal.Decimal,
	currency string,
	freq string,
	startDate time.Time,
	endDate pgtype.Date,
	totalInst pgtype.Int4,
	principal decimal.NullDecimal,
	rate decimal.NullDecimal,
	err error,
) {
	name = strings.TrimSpace(in.Name)
	if name == "" {
		err = fmt.Errorf("%w: name is required", ErrInvalidInput)
		return
	}
	amount, err = decimal.NewFromString(strings.TrimSpace(in.Amount))
	if err != nil || amount.IsNegative() {
		err = fmt.Errorf("%w: amount must be a non-negative decimal", ErrInvalidInput)
		return
	}
	currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "TWD"
	}
	if len(currency) != 3 {
		err = fmt.Errorf("%w: currency must be 3-letter ISO code", ErrInvalidInput)
		return
	}
	freq = strings.ToUpper(strings.TrimSpace(in.Frequency))
	if freq == "" {
		freq = "MONTHLY"
	}
	if !validFrequencies[freq] {
		err = fmt.Errorf("%w: frequency must be MONTHLY, QUARTERLY, or YEARLY", ErrInvalidInput)
		return
	}
	if in.BillingDay < 1 || in.BillingDay > 31 {
		err = fmt.Errorf("%w: billing_day must be between 1 and 31", ErrInvalidInput)
		return
	}
	startDate, err = time.Parse("2006-01-02", strings.TrimSpace(in.StartDate))
	if err != nil {
		err = fmt.Errorf("%w: start_date must be YYYY-MM-DD", ErrInvalidInput)
		return
	}
	if strings.TrimSpace(in.EndDate) != "" {
		ed, parseErr := time.Parse("2006-01-02", strings.TrimSpace(in.EndDate))
		if parseErr != nil || ed.Before(startDate) {
			err = fmt.Errorf("%w: end_date invalid or before start_date", ErrInvalidInput)
			return
		}
		endDate = pgtype.Date{Time: ed, Valid: true}
	}
	if in.IsLoan {
		if in.TotalInstallments != nil && *in.TotalInstallments > 0 {
			totalInst = pgtype.Int4{Int32: *in.TotalInstallments, Valid: true}
		}
		if strings.TrimSpace(in.PrincipalRemaining) != "" {
			p, parseErr := decimal.NewFromString(strings.TrimSpace(in.PrincipalRemaining))
			if parseErr != nil || p.IsNegative() {
				err = fmt.Errorf("%w: principal_remaining must be >= 0", ErrInvalidInput)
				return
			}
			principal = decimal.NullDecimal{Decimal: p, Valid: true}
		}
		if strings.TrimSpace(in.InterestRate) != "" {
			r, parseErr := decimal.NewFromString(strings.TrimSpace(in.InterestRate))
			if parseErr != nil || r.IsNegative() {
				err = fmt.Errorf("%w: interest_rate must be >= 0", ErrInvalidInput)
				return
			}
			rate = decimal.NullDecimal{Decimal: r, Valid: true}
		}
	}
	return
}

func (s *Service) CreateRecurring(ctx context.Context, userID uuid.UUID, in UpsertRecurringInput) (*RecurringRuleDTO, error) {
	name, amount, currency, freq, startDate, endDate, totalInst, principal, rate, err := s.parseRecurring(in)
	if err != nil {
		return nil, err
	}
	row, err := s.q.CreateRecurringRule(ctx, sqlc.CreateRecurringRuleParams{
		ID:                 uuid.New(),
		UserID:             userID,
		AccountID:          toNullUUID(in.AccountID),
		CategoryID:         toNullUUID(in.CategoryID),
		Name:               name,
		Amount:             amount,
		Currency:           currency,
		Frequency:          freq,
		BillingDay:         in.BillingDay,
		StartDate:          pgtype.Date{Time: startDate, Valid: true},
		EndDate:            endDate,
		IsLoan:             in.IsLoan,
		TotalInstallments:  totalInst,
		PaidInstallments:   in.PaidInstallments,
		PrincipalRemaining: principal,
		InterestRate:       rate,
		IsActive:           in.IsActive,
	})
	if err != nil {
		return nil, fmt.Errorf("create recurring rule: %w", err)
	}
	dto := toRecurringDTO(row)
	return &dto, nil
}

func (s *Service) UpdateRecurring(ctx context.Context, userID, id uuid.UUID, in UpsertRecurringInput) (*RecurringRuleDTO, error) {
	name, amount, currency, freq, startDate, endDate, totalInst, principal, rate, err := s.parseRecurring(in)
	if err != nil {
		return nil, err
	}
	row, err := s.q.UpdateRecurringRuleByUserAndID(ctx, sqlc.UpdateRecurringRuleByUserAndIDParams{
		ID:                 id,
		UserID:             userID,
		AccountID:          toNullUUID(in.AccountID),
		CategoryID:         toNullUUID(in.CategoryID),
		Name:               name,
		Amount:             amount,
		Currency:           currency,
		Frequency:          freq,
		BillingDay:         in.BillingDay,
		StartDate:          pgtype.Date{Time: startDate, Valid: true},
		EndDate:            endDate,
		IsLoan:             in.IsLoan,
		TotalInstallments:  totalInst,
		PaidInstallments:   in.PaidInstallments,
		PrincipalRemaining: principal,
		InterestRate:       rate,
		IsActive:           in.IsActive,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update recurring rule: %w", err)
	}
	dto := toRecurringDTO(row)
	return &dto, nil
}

func (s *Service) DeleteRecurring(ctx context.Context, userID, id uuid.UUID) error {
	affected, err := s.q.DeleteRecurringRuleByUserAndID(ctx, sqlc.DeleteRecurringRuleByUserAndIDParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete recurring rule: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Income Profiles ---

func (s *Service) ListIncomeProfiles(ctx context.Context, userID uuid.UUID) ([]IncomeProfileDTO, error) {
	rows, err := s.q.ListIncomeProfilesByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list income profiles: %w", err)
	}
	res := make([]IncomeProfileDTO, 0, len(rows))
	for _, r := range rows {
		res = append(res, toIncomeProfileDTO(r))
	}
	return res, nil
}

func (s *Service) CreateIncomeProfile(ctx context.Context, userID uuid.UUID, in UpsertIncomeProfileInput) (*IncomeProfileDTO, error) {
	name := strings.TrimSpace(in.Name)
	payType := strings.ToUpper(strings.TrimSpace(in.PayType))
	if name == "" || (payType != "MONTHLY" && payType != "ANNUAL") {
		return nil, fmt.Errorf("%w: invalid name or pay_type", ErrInvalidInput)
	}
	baseAmt, err := decimal.NewFromString(strings.TrimSpace(in.BaseAmount))
	if err != nil || baseAmt.IsNegative() {
		return nil, fmt.Errorf("%w: base_amount must be >= 0", ErrInvalidInput)
	}
	annualMonths := decimal.NewFromInt(12)
	if strings.TrimSpace(in.AnnualMonths) != "" {
		annualMonths, err = decimal.NewFromString(strings.TrimSpace(in.AnnualMonths))
		if err != nil || !annualMonths.IsPositive() {
			return nil, fmt.Errorf("%w: annual_months must be > 0", ErrInvalidInput)
		}
	}
	payDay := in.PayDay
	if payDay == 0 {
		payDay = 5
	}
	if payDay < 1 || payDay > 31 {
		return nil, fmt.Errorf("%w: pay_day must be 1..31", ErrInvalidInput)
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "TWD"
	}

	row, err := s.q.CreateIncomeProfile(ctx, sqlc.CreateIncomeProfileParams{
		ID:           uuid.New(),
		UserID:       userID,
		Name:         name,
		PayType:      payType,
		BaseAmount:   baseAmt,
		AnnualMonths: annualMonths,
		PayDay:       payDay,
		Currency:     currency,
		IsActive:     in.IsActive,
	})
	if err != nil {
		return nil, fmt.Errorf("create income profile: %w", err)
	}
	dto := toIncomeProfileDTO(row)
	return &dto, nil
}

func (s *Service) DeleteIncomeProfile(ctx context.Context, userID, id uuid.UUID) error {
	affected, err := s.q.DeleteIncomeProfileByUserAndID(ctx, sqlc.DeleteIncomeProfileByUserAndIDParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete income profile: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Monthly Incomes & Overrides ---

func (s *Service) ListMonthlyIncomes(ctx context.Context, userID uuid.UUID, yearMonth string) ([]MonthlyIncomeDTO, error) {
	if _, err := time.Parse("2006-01", strings.TrimSpace(yearMonth)); err != nil {
		return nil, fmt.Errorf("%w: year_month must be YYYY-MM", ErrInvalidInput)
	}

	profiles, err := s.q.ListIncomeProfilesByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list income profiles: %w", err)
	}
	persisted, err := s.q.ListMonthlyIncomesByUserAndMonth(ctx, sqlc.ListMonthlyIncomesByUserAndMonthParams{
		UserID:    userID,
		YearMonth: yearMonth,
	})
	if err != nil {
		return nil, fmt.Errorf("list monthly incomes: %w", err)
	}

	byProfile := make(map[uuid.UUID]sqlc.MonthlyIncome, len(persisted))
	for _, m := range persisted {
		if m.IncomeProfileID.Valid {
			byProfile[m.IncomeProfileID.UUID] = m
		}
	}

	res := make([]MonthlyIncomeDTO, 0, len(profiles))
	for _, p := range profiles {
		if m, exists := byProfile[p.ID]; exists {
			var adjs []IncomeAdjustment
			_ = json.Unmarshal(m.Adjustments, &adjs)
			if adjs == nil {
				adjs = []IncomeAdjustment{}
			}
			idCopy := m.ID
			res = append(res, MonthlyIncomeDTO{
				ID:              &idCopy,
				IncomeProfileID: p.ID,
				ProfileName:     p.Name,
				Currency:        strings.TrimSpace(p.Currency),
				YearMonth:       yearMonth,
				ExpectedAmount:  m.ExpectedAmount.StringFixed(4),
				ActualAmount:    m.ActualAmount.StringFixed(4),
				Adjustments:     adjs,
				Note:            m.Note.String,
				IsOverridden:    m.IsOverridden,
			})
		} else if p.IsActive {
			expected, _ := CalculateMonthlyExpectedIncome(p.PayType, p.BaseAmount, p.AnnualMonths)
			res = append(res, MonthlyIncomeDTO{
				IncomeProfileID: p.ID,
				ProfileName:     p.Name,
				Currency:        strings.TrimSpace(p.Currency),
				YearMonth:       yearMonth,
				ExpectedAmount:  expected.StringFixed(4),
				ActualAmount:    expected.StringFixed(4),
				Adjustments:     []IncomeAdjustment{},
				IsOverridden:    false,
			})
		}
	}
	return res, nil
}

func (s *Service) OverrideMonthlyIncome(ctx context.Context, userID uuid.UUID, yearMonth string, in OverrideMonthlyIncomeInput) (*MonthlyIncomeDTO, error) {
	if _, err := time.Parse("2006-01", strings.TrimSpace(yearMonth)); err != nil {
		return nil, fmt.Errorf("%w: year_month must be YYYY-MM", ErrInvalidInput)
	}

	profile, err := s.q.GetIncomeProfileByUserAndID(ctx, sqlc.GetIncomeProfileByUserAndIDParams{
		ID:     in.IncomeProfileID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get income profile: %w", err)
	}

	expected, err := CalculateMonthlyExpectedIncome(profile.PayType, profile.BaseAmount, profile.AnnualMonths)
	if err != nil {
		return nil, err
	}

	adjs := in.Adjustments
	if adjs == nil {
		adjs = []IncomeAdjustment{}
	}

	var actual decimal.Decimal
	if strings.TrimSpace(in.ActualAmount) != "" {
		actual, err = decimal.NewFromString(strings.TrimSpace(in.ActualAmount))
		if err != nil {
			return nil, fmt.Errorf("%w: invalid actual_amount", ErrInvalidInput)
		}
	} else {
		actual, err = ApplyIncomeAdjustments(expected, adjs)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid adjustment amount", ErrInvalidInput)
		}
	}

	adjJSON, _ := json.Marshal(adjs)
	row, err := s.q.UpsertMonthlyIncome(ctx, sqlc.UpsertMonthlyIncomeParams{
		ID:              uuid.New(),
		UserID:          userID,
		IncomeProfileID: uuid.NullUUID{UUID: profile.ID, Valid: true},
		YearMonth:       yearMonth,
		ExpectedAmount:  expected,
		ActualAmount:    actual,
		Adjustments:     adjJSON,
		Note:            pgtype.Text{String: strings.TrimSpace(in.Note), Valid: strings.TrimSpace(in.Note) != ""},
		IsOverridden:    true,
	})
	if err != nil {
		return nil, fmt.Errorf("upsert monthly income: %w", err)
	}

	idCopy := row.ID
	return &MonthlyIncomeDTO{
		ID:              &idCopy,
		IncomeProfileID: profile.ID,
		ProfileName:     profile.Name,
		Currency:        strings.TrimSpace(profile.Currency),
		YearMonth:       row.YearMonth,
		ExpectedAmount:  row.ExpectedAmount.StringFixed(4),
		ActualAmount:    row.ActualAmount.StringFixed(4),
		Adjustments:     adjs,
		Note:            row.Note.String,
		IsOverridden:    row.IsOverridden,
	}, nil
}

func toNullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func fromNullUUID(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	v := n.UUID
	return &v
}

func toRecurringDTO(r sqlc.RecurringRule) RecurringRuleDTO {
	dto := RecurringRuleDTO{
		ID:               r.ID,
		AccountID:        fromNullUUID(r.AccountID),
		CategoryID:       fromNullUUID(r.CategoryID),
		Name:             r.Name,
		Amount:           r.Amount.StringFixed(4),
		Currency:         strings.TrimSpace(r.Currency),
		Frequency:        r.Frequency,
		BillingDay:       r.BillingDay,
		StartDate:        r.StartDate.Time.Format("2006-01-02"),
		IsLoan:           r.IsLoan,
		PaidInstallments: r.PaidInstallments,
		IsActive:         r.IsActive,
	}
	if r.EndDate.Valid {
		s := r.EndDate.Time.Format("2006-01-02")
		dto.EndDate = &s
	}
	if r.TotalInstallments.Valid {
		v := r.TotalInstallments.Int32
		dto.TotalInstallments = &v
		rem, pct := ComputeLoanProgress(v, r.PaidInstallments)
		dto.RemainingInstallments = rem
		dto.LoanProgressPercent = pct
	} else {
		dto.LoanProgressPercent = "0.00"
	}
	if r.PrincipalRemaining.Valid {
		s := r.PrincipalRemaining.Decimal.StringFixed(4)
		dto.PrincipalRemaining = &s
	}
	if r.InterestRate.Valid {
		s := r.InterestRate.Decimal.StringFixed(4)
		dto.InterestRate = &s
	}
	if r.LastGeneratedMonth.Valid {
		s := r.LastGeneratedMonth.String
		dto.LastGeneratedMonth = &s
	}
	return dto
}

func toIncomeProfileDTO(r sqlc.IncomeProfile) IncomeProfileDTO {
	expected, _ := CalculateMonthlyExpectedIncome(r.PayType, r.BaseAmount, r.AnnualMonths)
	return IncomeProfileDTO{
		ID:              r.ID,
		Name:            r.Name,
		PayType:         r.PayType,
		BaseAmount:      r.BaseAmount.StringFixed(4),
		AnnualMonths:    r.AnnualMonths.StringFixed(2),
		ExpectedMonthly: expected.StringFixed(4),
		PayDay:          r.PayDay,
		Currency:        strings.TrimSpace(r.Currency),
		IsActive:        r.IsActive,
	}
}

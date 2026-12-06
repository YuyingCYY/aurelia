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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrInvalidInput = errors.New("invalid input")
)

type NetWorthSnapshotDTO struct {
	SnapshotDate     string `json:"snapshot_date"`
	BaseCurrency     string `json:"base_currency"`
	CashTotal        string `json:"cash_total"`
	StockMarketValue string `json:"stock_market_value"`
	StockCostBasis   string `json:"stock_cost_basis"`
	LiabilitiesTotal string `json:"liabilities_total"`
	NetWorth         string `json:"net_worth"`
}

type BudgetDTO struct {
	ID             uuid.UUID  `json:"id"`
	CategoryID     *uuid.UUID `json:"category_id,omitempty"`
	CategoryName   string     `json:"category_name"`
	CategoryColor  string     `json:"category_color"`
	Amount         string     `json:"amount"`
	Currency       string     `json:"currency"`
	AlertThreshold int16      `json:"alert_threshold"`
	SpentAmount    string     `json:"spent_amount"`
	Remaining      string     `json:"remaining"`
	UsagePercent   string     `json:"usage_percent"`
	Status         string     `json:"status"` // OK | WARNING | EXCEEDED
}

type DashboardNetWorthDTO struct {
	YearMonth string                `json:"year_month"`
	Current   NetWorthSnapshotDTO   `json:"current"`
	History   []NetWorthSnapshotDTO `json:"history"`
	Budgets   []BudgetDTO           `json:"budgets"`
	Alerts    []BudgetDTO           `json:"alerts"`
}

type UpsertBudgetInput struct {
	CategoryID     *uuid.UUID
	Amount         string
	Currency       string
	AlertThreshold int16
}

type Service struct {
	pool      *pgxpool.Pool
	q         *sqlc.Queries
	metaSvc   *ledger.MetaService
	portSvc   *portfolio.Service
}

func NewService(pool *pgxpool.Pool, metaSvc *ledger.MetaService, portSvc *portfolio.Service) *Service {
	return &Service{
		pool:    pool,
		q:       sqlc.New(pool),
		metaSvc: metaSvc,
		portSvc: portSvc,
	}
}

func (s *Service) loadFXTable(ctx context.Context) (FXTable, error) {
	rows, err := s.q.ListLatestFXRates(ctx)
	if err != nil {
		return nil, fmt.Errorf("load latest fx rates: %w", err)
	}
	fx := make(FXTable, len(rows))
	for _, r := range rows {
		fx[fxKey(r.BaseCurrency, r.QuoteCurrency)] = r.Rate
	}
	return fx, nil
}

func (s *Service) computeBreakdown(ctx context.Context, userID uuid.UUID, baseCurrency string, fx FXTable) (NetWorthBreakdown, error) {
	accounts, err := s.metaSvc.ListAccounts(ctx, userID, false)
	if err != nil {
		return NetWorthBreakdown{}, fmt.Errorf("list accounts: %w", err)
	}
	accVals := make([]AccountValue, 0, len(accounts))
	for _, a := range accounts {
		bal, err := decimal.NewFromString(a.CurrentBalance)
		if err != nil {
			continue
		}
		accVals = append(accVals, AccountValue{
			Type:     a.Type,
			Currency: a.Currency,
			Balance:  bal,
		})
	}

	holdings, err := s.portSvc.ListHoldings(ctx, userID, "ALL", false)
	if err != nil {
		return NetWorthBreakdown{}, fmt.Errorf("list holdings: %w", err)
	}
	holdVals := make([]HoldingValue, 0, len(holdings))
	for _, h := range holdings {
		cost, _ := decimal.NewFromString(h.CostBasis)
		mv := cost
		if h.MarketValue != nil && *h.MarketValue != "" {
			if parsed, err := decimal.NewFromString(*h.MarketValue); err == nil && parsed.IsPositive() {
				mv = parsed
			}
		}
		holdVals = append(holdVals, HoldingValue{
			Currency:    h.Currency,
			MarketValue: mv,
			CostBasis:   cost,
		})
	}

	loans, err := s.q.ListActiveLoansByUser(ctx, userID)
	if err != nil {
		return NetWorthBreakdown{}, fmt.Errorf("list active loans: %w", err)
	}
	loanVals := make([]LoanValue, 0, len(loans))
	for _, l := range loans {
		if l.PrincipalRemaining.Valid && l.PrincipalRemaining.Decimal.IsPositive() {
			loanVals = append(loanVals, LoanValue{
				Currency:           l.Currency,
				PrincipalRemaining: l.PrincipalRemaining.Decimal,
			})
		}
	}

	return ComputeNetWorthBreakdown(baseCurrency, accVals, holdVals, loanVals, fx), nil
}

// TakeSnapshotForUser computes and upserts a single user's daily net worth snapshot.
func (s *Service) TakeSnapshotForUser(ctx context.Context, userID uuid.UUID, baseCurrency string, snapshotDate time.Time) (*NetWorthSnapshotDTO, error) {
	fx, err := s.loadFXTable(ctx)
	if err != nil {
		return nil, err
	}
	return s.takeSnapshotWithFX(ctx, userID, baseCurrency, snapshotDate, fx)
}

func (s *Service) takeSnapshotWithFX(ctx context.Context, userID uuid.UUID, baseCurrency string, snapshotDate time.Time, fx FXTable) (*NetWorthSnapshotDTO, error) {
	if snapshotDate.IsZero() {
		snapshotDate = time.Now().UTC()
	}
	day := time.Date(snapshotDate.Year(), snapshotDate.Month(), snapshotDate.Day(), 0, 0, 0, 0, time.UTC)

	b, err := s.computeBreakdown(ctx, userID, baseCurrency, fx)
	if err != nil {
		return nil, err
	}

	row, err := s.q.UpsertNetWorthSnapshot(ctx, sqlc.UpsertNetWorthSnapshotParams{
		UserID:           userID,
		SnapshotDate:     pgtype.Date{Time: day, Valid: true},
		BaseCurrency:     b.BaseCurrency,
		CashTotal:        b.CashTotal,
		StockMarketValue: b.StockMarketValue,
		StockCostBasis:   b.StockCostBasis,
		LiabilitiesTotal: b.LiabilitiesTotal,
		NetWorth:         b.NetWorth,
	})
	if err != nil {
		return nil, fmt.Errorf("upsert net worth snapshot: %w", err)
	}
	dto := toSnapshotDTO(row)
	return &dto, nil
}

// TakeSnapshotsAllUsers snapshots daily net worth for every user in the platform.
// Strictly idempotent via ON CONFLICT (user_id, snapshot_date) DO UPDATE.
func (s *Service) TakeSnapshotsAllUsers(ctx context.Context, snapshotDate time.Time) (int, error) {
	users, err := s.q.ListAllUsersForSnapshot(ctx)
	if err != nil {
		return 0, fmt.Errorf("list users for snapshot: %w", err)
	}
	if len(users) == 0 {
		return 0, nil
	}

	fx, err := s.loadFXTable(ctx)
	if err != nil {
		return 0, err
	}

	processed := 0
	for _, u := range users {
		if _, err := s.takeSnapshotWithFX(ctx, u.ID, u.BaseCurrency, snapshotDate, fx); err != nil {
			return processed, fmt.Errorf("snapshot user %s: %w", u.ID, err)
		}
		processed++
	}
	return processed, nil
}

func (s *Service) getUserBaseCurrency(ctx context.Context, userID uuid.UUID) (string, error) {
	u, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return "TWD", err
	}
	if strings.TrimSpace(u.BaseCurrency) == "" {
		return "TWD", nil
	}
	return strings.TrimSpace(u.BaseCurrency), nil
}

// GetDashboardNetWorth returns live net worth breakdown, historical snapshots, and monthly budget alerts.
func (s *Service) GetDashboardNetWorth(ctx context.Context, userID uuid.UUID, days int, yearMonth string) (*DashboardNetWorthDTO, error) {
	if days <= 0 || days > 1825 {
		days = 30
	}
	now := time.Now().UTC()
	if strings.TrimSpace(yearMonth) == "" {
		yearMonth = now.Format("2006-01")
	}

	baseCurrency, err := s.getUserBaseCurrency(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load user base currency: %w", err)
	}
	fx, err := s.loadFXTable(ctx)
	if err != nil {
		return nil, err
	}

	currentBreakdown, err := s.computeBreakdown(ctx, userID, baseCurrency, fx)
	if err != nil {
		return nil, err
	}
	currentDTO := NetWorthSnapshotDTO{
		SnapshotDate:     now.Format("2006-01-02"),
		BaseCurrency:     currentBreakdown.BaseCurrency,
		CashTotal:        currentBreakdown.CashTotal.StringFixed(4),
		StockMarketValue: currentBreakdown.StockMarketValue.StringFixed(4),
		StockCostBasis:   currentBreakdown.StockCostBasis.StringFixed(4),
		LiabilitiesTotal: currentBreakdown.LiabilitiesTotal.StringFixed(4),
		NetWorth:         currentBreakdown.NetWorth.StringFixed(4),
	}

	fromDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -days)
	histRows, err := s.q.ListNetWorthSnapshotsByUser(ctx, sqlc.ListNetWorthSnapshotsByUserParams{
		UserID:       userID,
		SnapshotDate: pgtype.Date{Time: fromDate, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list net worth snapshots: %w", err)
	}
	history := make([]NetWorthSnapshotDTO, 0, len(histRows))
	for _, r := range histRows {
		history = append(history, toSnapshotDTO(r))
	}

	budgets, err := s.ListBudgets(ctx, userID, yearMonth)
	if err != nil {
		return nil, err
	}
	alerts := make([]BudgetDTO, 0)
	for _, b := range budgets {
		if b.Status == "WARNING" || b.Status == "EXCEEDED" {
			alerts = append(alerts, b)
		}
	}

	return &DashboardNetWorthDTO{
		YearMonth: yearMonth,
		Current:   currentDTO,
		History:   history,
		Budgets:   budgets,
		Alerts:    alerts,
	}, nil
}

// --- Budgets ---

func parseMonthBounds(yearMonth string) (time.Time, time.Time, string, error) {
	ym := strings.TrimSpace(yearMonth)
	if ym == "" {
		ym = time.Now().UTC().Format("2006-01")
	}
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return time.Time{}, time.Time{}, "", fmt.Errorf("%w: year_month must be YYYY-MM", ErrInvalidInput)
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	return start, end, ym, nil
}

func (s *Service) ListBudgets(ctx context.Context, userID uuid.UUID, yearMonth string) ([]BudgetDTO, error) {
	start, end, _, err := parseMonthBounds(yearMonth)
	if err != nil {
		return nil, err
	}

	rows, err := s.q.ListBudgetsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}

	spentRows, err := s.q.SumMonthlyExpensesByCategory(ctx, sqlc.SumMonthlyExpensesByCategoryParams{
		UserID:   userID,
		TxDate:   pgtype.Date{Time: start, Valid: true},
		TxDate_2: pgtype.Date{Time: end, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("sum monthly expenses by category: %w", err)
	}

	spentByCat := make(map[uuid.UUID]decimal.Decimal, len(spentRows))
	totalSpent := decimal.Zero
	for _, sr := range spentRows {
		totalSpent = totalSpent.Add(sr.TotalSpent)
		if sr.CategoryID.Valid {
			spentByCat[sr.CategoryID.UUID] = sr.TotalSpent
		}
	}

	out := make([]BudgetDTO, 0, len(rows))
	for _, r := range rows {
		var catID *uuid.UUID
		spent := totalSpent
		if r.CategoryID.Valid {
			id := r.CategoryID.UUID
			catID = &id
			spent = spentByCat[id]
		}
		eval := EvaluateBudgetStatus(spent, r.Amount, r.AlertThreshold)
		out = append(out, BudgetDTO{
			ID:             r.ID,
			CategoryID:     catID,
			CategoryName:   r.CategoryName,
			CategoryColor:  r.CategoryColor,
			Amount:         r.Amount.StringFixed(4),
			Currency:       strings.TrimSpace(r.Currency),
			AlertThreshold: r.AlertThreshold,
			SpentAmount:    spent.StringFixed(4),
			Remaining:      eval.Remaining.StringFixed(4),
			UsagePercent:   eval.UsagePercent.StringFixed(2),
			Status:         eval.Status,
		})
	}
	return out, nil
}

func (s *Service) UpsertBudget(ctx context.Context, userID uuid.UUID, in UpsertBudgetInput) (*BudgetDTO, error) {
	amount, err := decimal.NewFromString(strings.TrimSpace(in.Amount))
	if err != nil || !amount.IsPositive() {
		return nil, fmt.Errorf("%w: amount must be a positive decimal", ErrInvalidInput)
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "TWD"
	}
	if len(currency) != 3 {
		return nil, fmt.Errorf("%w: currency must be 3-letter ISO code", ErrInvalidInput)
	}
	threshold := in.AlertThreshold
	if threshold == 0 {
		threshold = 80
	}
	if threshold < 1 || threshold > 100 {
		return nil, fmt.Errorf("%w: alert_threshold must be between 1 and 100", ErrInvalidInput)
	}

	var savedID uuid.UUID
	if in.CategoryID == nil {
		existingID, err := s.q.GetOverallBudgetByUser(ctx, userID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("check overall budget: %w", err)
		}
		if err == nil {
			row, err := s.q.UpdateBudgetByUserAndID(ctx, sqlc.UpdateBudgetByUserAndIDParams{
				ID:             existingID,
				UserID:         userID,
				Amount:         amount,
				Currency:       currency,
				AlertThreshold: threshold,
			})
			if err != nil {
				return nil, fmt.Errorf("update overall budget: %w", err)
			}
			savedID = row.ID
		} else {
			row, err := s.q.InsertOverallBudget(ctx, sqlc.InsertOverallBudgetParams{
				ID:             uuid.New(),
				UserID:         userID,
				Amount:         amount,
				Currency:       currency,
				AlertThreshold: threshold,
			})
			if err != nil {
				return nil, fmt.Errorf("insert overall budget: %w", err)
			}
			savedID = row.ID
		}
	} else {
		row, err := s.q.UpsertCategoryBudget(ctx, sqlc.UpsertCategoryBudgetParams{
			ID:             uuid.New(),
			UserID:         userID,
			CategoryID:     uuid.NullUUID{UUID: *in.CategoryID, Valid: true},
			Amount:         amount,
			Currency:       currency,
			AlertThreshold: threshold,
		})
		if err != nil {
			return nil, fmt.Errorf("upsert category budget: %w", err)
		}
		savedID = row.ID
	}

	list, err := s.ListBudgets(ctx, userID, time.Now().UTC().Format("2006-01"))
	if err != nil {
		return nil, err
	}
	for _, b := range list {
		if b.ID == savedID {
			return &b, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Service) DeleteBudget(ctx context.Context, userID, id uuid.UUID) error {
	affected, err := s.q.DeleteBudgetByUserAndID(ctx, sqlc.DeleteBudgetByUserAndIDParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete budget: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func toSnapshotDTO(row sqlc.NetWorthSnapshot) NetWorthSnapshotDTO {
	return NetWorthSnapshotDTO{
		SnapshotDate:     row.SnapshotDate.Time.Format("2006-01-02"),
		BaseCurrency:     strings.TrimSpace(row.BaseCurrency),
		CashTotal:        row.CashTotal.StringFixed(4),
		StockMarketValue: row.StockMarketValue.StringFixed(4),
		StockCostBasis:   row.StockCostBasis.StringFixed(4),
		LiabilitiesTotal: row.LiabilitiesTotal.StringFixed(4),
		NetWorth:         row.NetWorth.StringFixed(4),
	}
}

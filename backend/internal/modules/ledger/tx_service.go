package ledger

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
)

var (
	ErrInvalidDateRange    = errors.New("invalid date range")
	ErrSameAccountTransfer = errors.New("source and destination accounts must be different")
)

var validTxTypes = map[string]bool{
	"EXPENSE":  true,
	"INCOME":   true,
	"TRANSFER": true,
}

type TransactionDTO struct {
	ID              uuid.UUID  `json:"id"`
	AccountID       *uuid.UUID `json:"account_id,omitempty"`
	ToAccountID     *uuid.UUID `json:"to_account_id,omitempty"`
	CategoryID      *uuid.UUID `json:"category_id,omitempty"`
	RecurringRuleID *uuid.UUID `json:"recurring_rule_id,omitempty"`
	Type            string     `json:"type"`
	Amount          string     `json:"amount"`
	Currency        string     `json:"currency"`
	ExchangeRate    string     `json:"exchange_rate"`
	BaseAmount      string     `json:"base_amount"`
	TxDate          string     `json:"tx_date"`
	Note            string     `json:"note"`
	Source          string     `json:"source"`
	Tags            []TagDTO   `json:"tags"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type TransactionSummary struct {
	TotalExpense string `json:"total_expense"`
	TotalIncome  string `json:"total_income"`
	NetCashflow  string `json:"net_cashflow"`
}

type ListTransactionsResult struct {
	Items   []TransactionDTO   `json:"items"`
	Summary TransactionSummary `json:"summary"`
	Total   int64              `json:"-"`
	Page    int                `json:"-"`
	Size    int                `json:"-"`
}

type UpsertTransactionInput struct {
	AccountID    *uuid.UUID
	ToAccountID  *uuid.UUID
	CategoryID   *uuid.UUID
	Type         string
	Amount       string
	Currency     string
	ExchangeRate string
	TxDate       string
	Note         string
	TagIDs       []uuid.UUID
}

type TransactionFilter struct {
	YearMonth  string
	StartDate  string
	EndDate    string
	Type       string
	AccountID  *uuid.UUID
	CategoryID *uuid.UUID
	TagID      *uuid.UUID
	Keyword    string
	Page       int
	PageSize   int
}

type TxService struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewTxService(pool *pgxpool.Pool) *TxService {
	return &TxService{
		pool: pool,
		q:    sqlc.New(pool),
	}
}

// ParseDateRange parses either year_month (YYYY-MM) or explicit start_date / end_date (YYYY-MM-DD).
func ParseDateRange(yearMonth, startStr, endStr string) (start, end *time.Time, err error) {
	yearMonth = strings.TrimSpace(yearMonth)
	startStr = strings.TrimSpace(startStr)
	endStr = strings.TrimSpace(endStr)

	if yearMonth != "" {
		t, parseErr := time.Parse("2006-01", yearMonth)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%w: year_month must be YYYY-MM", ErrInvalidDateRange)
		}
		firstDay := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		lastDay := firstDay.AddDate(0, 1, -1)
		return &firstDay, &lastDay, nil
	}

	if startStr != "" {
		t, parseErr := time.Parse("2006-01-02", startStr)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%w: invalid start_date", ErrInvalidDateRange)
		}
		start = &t
	}
	if endStr != "" {
		t, parseErr := time.Parse("2006-01-02", endStr)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%w: invalid end_date", ErrInvalidDateRange)
		}
		end = &t
	}
	if start != nil && end != nil && start.After(*end) {
		return nil, nil, fmt.Errorf("%w: start_date 不能晚於 end_date", ErrInvalidDateRange)
	}
	return start, end, nil
}

// ParsePositiveDecimal parses a strictly positive (> 0) financial decimal string.
func ParsePositiveDecimal(raw string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero, fmt.Errorf("%w: invalid decimal format", ErrInvalidInput)
	}
	if !d.IsPositive() {
		return decimal.Zero, fmt.Errorf("%w: amount must be greater than 0", ErrInvalidInput)
	}
	return d, nil
}

func (s *TxService) validateUpsert(ctx context.Context, userID uuid.UUID, in UpsertTransactionInput) (
	txType string,
	amount decimal.Decimal,
	currency string,
	fxRate decimal.Decimal,
	baseAmount decimal.Decimal,
	txDate time.Time,
	accID uuid.NullUUID,
	toAccID uuid.NullUUID,
	catID uuid.NullUUID,
	uniqueTags []uuid.UUID,
	err error,
) {
	txType = strings.ToUpper(strings.TrimSpace(in.Type))
	if !validTxTypes[txType] {
		err = fmt.Errorf("%w: type must be EXPENSE, INCOME, or TRANSFER", ErrInvalidInput)
		return
	}

	amount, err = ParsePositiveDecimal(in.Amount)
	if err != nil {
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

	fxRate = decimal.NewFromInt(1)
	if strings.TrimSpace(in.ExchangeRate) != "" {
		fxRate, err = ParsePositiveDecimal(in.ExchangeRate)
		if err != nil {
			err = fmt.Errorf("%w: exchange_rate must be > 0", ErrInvalidInput)
			return
		}
	}
	baseAmount = amount.Mul(fxRate).Round(4)

	txDate, err = time.Parse("2006-01-02", strings.TrimSpace(in.TxDate))
	if err != nil {
		err = fmt.Errorf("%w: tx_date must be valid YYYY-MM-DD", ErrInvalidDateRange)
		return
	}

	if in.AccountID != nil && *in.AccountID != uuid.Nil {
		if _, dbErr := s.q.GetAccountByUserAndID(ctx, sqlc.GetAccountByUserAndIDParams{
			ID:     *in.AccountID,
			UserID: userID,
		}); dbErr != nil {
			err = fmt.Errorf("%w: account not found", ErrNotFound)
			return
		}
		accID = uuid.NullUUID{UUID: *in.AccountID, Valid: true}
	}

	if txType == "TRANSFER" {
		if !accID.Valid || in.ToAccountID == nil || *in.ToAccountID == uuid.Nil {
			err = fmt.Errorf("%w: TRANSFER requires both account_id and to_account_id", ErrInvalidInput)
			return
		}
		if accID.UUID == *in.ToAccountID {
			err = ErrSameAccountTransfer
			return
		}
		if _, dbErr := s.q.GetAccountByUserAndID(ctx, sqlc.GetAccountByUserAndIDParams{
			ID:     *in.ToAccountID,
			UserID: userID,
		}); dbErr != nil {
			err = fmt.Errorf("%w: destination account not found", ErrNotFound)
			return
		}
		toAccID = uuid.NullUUID{UUID: *in.ToAccountID, Valid: true}
		// Transfers never belong to an expense/income category
		catID = uuid.NullUUID{}
	} else {
		if in.CategoryID != nil && *in.CategoryID != uuid.Nil {
			if _, dbErr := s.q.GetCategoryByUserAndID(ctx, sqlc.GetCategoryByUserAndIDParams{
				ID:     *in.CategoryID,
				UserID: uuid.NullUUID{UUID: userID, Valid: true},
			}); dbErr != nil {
				err = fmt.Errorf("%w: category not found", ErrNotFound)
				return
			}
			catID = uuid.NullUUID{UUID: *in.CategoryID, Valid: true}
		}
	}

	// Deduplicate and verify ownership of all tag IDs
	seen := make(map[uuid.UUID]struct{}, len(in.TagIDs))
	for _, tid := range in.TagIDs {
		if tid == uuid.Nil {
			continue
		}
		if _, exists := seen[tid]; !exists {
			seen[tid] = struct{}{}
			uniqueTags = append(uniqueTags, tid)
		}
	}
	if len(uniqueTags) > 0 {
		ownedCount, dbErr := s.q.CountOwnedTags(ctx, sqlc.CountOwnedTagsParams{
			UserID:  userID,
			Column2: uniqueTags,
		})
		if dbErr != nil {
			err = fmt.Errorf("verify tags: %w", dbErr)
			return
		}
		if int(ownedCount) != len(uniqueTags) {
			err = fmt.Errorf("%w: one or more tags not found", ErrNotFound)
			return
		}
	}
	return
}

func (s *TxService) Create(ctx context.Context, userID uuid.UUID, in UpsertTransactionInput) (*TransactionDTO, error) {
	txType, amount, currency, fxRate, baseAmount, txDate, accID, toAccID, catID, uniqueTags, err := s.validateUpsert(ctx, userID, in)
	if err != nil {
		return nil, err
	}

	dbTx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create tx: %w", err)
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	qtx := s.q.WithTx(dbTx)
	row, err := qtx.CreateTransaction(ctx, sqlc.CreateTransactionParams{
		ID:           uuid.New(),
		UserID:       userID,
		AccountID:    accID,
		ToAccountID:  toAccID,
		CategoryID:   catID,
		Type:         txType,
		Amount:       amount,
		Currency:     currency,
		ExchangeRate: fxRate,
		BaseAmount:   baseAmount,
		TxDate:       pgtype.Date{Time: txDate, Valid: true},
		Note:         pgtype.Text{String: strings.TrimSpace(in.Note), Valid: strings.TrimSpace(in.Note) != ""},
		Source:       "MANUAL",
	})
	if err != nil {
		return nil, fmt.Errorf("insert transaction: %w", err)
	}

	for _, tid := range uniqueTags {
		if err := qtx.AttachTransactionTag(ctx, sqlc.AttachTransactionTagParams{
			TransactionID: row.ID,
			TagID:         tid,
		}); err != nil {
			return nil, fmt.Errorf("attach tag: %w", err)
		}
	}

	if err := dbTx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create tx: %w", err)
	}

	tagsMap, err := s.loadTagsMap(ctx, userID, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	dto := toTxDTO(row, tagsMap[row.ID])
	return &dto, nil
}

func (s *TxService) Update(ctx context.Context, userID, txID uuid.UUID, in UpsertTransactionInput) (*TransactionDTO, error) {
	txType, amount, currency, fxRate, baseAmount, txDate, accID, toAccID, catID, uniqueTags, err := s.validateUpsert(ctx, userID, in)
	if err != nil {
		return nil, err
	}

	dbTx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin update tx: %w", err)
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	qtx := s.q.WithTx(dbTx)
	row, err := qtx.UpdateTransactionByUserAndID(ctx, sqlc.UpdateTransactionByUserAndIDParams{
		ID:           txID,
		UserID:       userID,
		AccountID:    accID,
		ToAccountID:  toAccID,
		CategoryID:   catID,
		Type:         txType,
		Amount:       amount,
		Currency:     currency,
		ExchangeRate: fxRate,
		BaseAmount:   baseAmount,
		TxDate:       pgtype.Date{Time: txDate, Valid: true},
		Note:         pgtype.Text{String: strings.TrimSpace(in.Note), Valid: strings.TrimSpace(in.Note) != ""},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update transaction: %w", err)
	}

	if err := qtx.ClearTransactionTags(ctx, row.ID); err != nil {
		return nil, fmt.Errorf("clear tags: %w", err)
	}
	for _, tid := range uniqueTags {
		if err := qtx.AttachTransactionTag(ctx, sqlc.AttachTransactionTagParams{
			TransactionID: row.ID,
			TagID:         tid,
		}); err != nil {
			return nil, fmt.Errorf("attach tag: %w", err)
		}
	}

	if err := dbTx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update tx: %w", err)
	}

	tagsMap, err := s.loadTagsMap(ctx, userID, []uuid.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	dto := toTxDTO(row, tagsMap[row.ID])
	return &dto, nil
}

func (s *TxService) Delete(ctx context.Context, userID, txID uuid.UUID) error {
	affected, err := s.q.DeleteTransactionByUserAndID(ctx, sqlc.DeleteTransactionByUserAndIDParams{
		ID:     txID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete transaction: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *TxService) List(ctx context.Context, userID uuid.UUID, f TransactionFilter) (*ListTransactionsResult, error) {
	start, end, err := ParseDateRange(f.YearMonth, f.StartDate, f.EndDate)
	if err != nil {
		return nil, err
	}

	txType := strings.ToUpper(strings.TrimSpace(f.Type))
	if txType != "" && !validTxTypes[txType] {
		return nil, fmt.Errorf("%w: invalid type filter", ErrInvalidInput)
	}

	page := f.Page
	if page < 1 {
		page = 1
	}
	size := f.PageSize
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}

	var startDate, endDate pgtype.Date
	if start != nil {
		startDate = pgtype.Date{Time: *start, Valid: true}
	}
	if end != nil {
		endDate = pgtype.Date{Time: *end, Valid: true}
	}

	accID := toNullUUID(f.AccountID)
	catID := toNullUUID(f.CategoryID)
	tagID := toNullUUID(f.TagID)
	kw := strings.TrimSpace(f.Keyword)

	summaryRow, err := s.q.SummarizeTransactionsFiltered(ctx, sqlc.SummarizeTransactionsFilteredParams{
		UserID:     userID,
		StartDate:  startDate,
		EndDate:    endDate,
		TxType:     txType,
		AccountID:  accID,
		CategoryID: catID,
		TagID:      tagID,
		Keyword:    kw,
	})
	if err != nil {
		return nil, fmt.Errorf("summarize transactions: %w", err)
	}

	rows, err := s.q.ListTransactionsFiltered(ctx, sqlc.ListTransactionsFilteredParams{
		UserID:     userID,
		StartDate:  startDate,
		EndDate:    endDate,
		TxType:     txType,
		AccountID:  accID,
		CategoryID: catID,
		TagID:      tagID,
		Keyword:    kw,
		PageLimit:  int32(size),
		PageOffset: int32((page - 1) * size),
	})
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}

	txIDs := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		txIDs[i] = r.ID
	}
	tagsMap, err := s.loadTagsMap(ctx, userID, txIDs)
	if err != nil {
		return nil, err
	}

	items := make([]TransactionDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, toTxDTO(r, tagsMap[r.ID]))
	}

	net := summaryRow.TotalIncome.Sub(summaryRow.TotalExpense)
	return &ListTransactionsResult{
		Items: items,
		Summary: TransactionSummary{
			TotalExpense: summaryRow.TotalExpense.StringFixed(4),
			TotalIncome:  summaryRow.TotalIncome.StringFixed(4),
			NetCashflow:  net.StringFixed(4),
		},
		Total: summaryRow.TotalCount,
		Page:  page,
		Size:  size,
	}, nil
}

func (s *TxService) loadTagsMap(ctx context.Context, userID uuid.UUID, txIDs []uuid.UUID) (map[uuid.UUID][]TagDTO, error) {
	result := make(map[uuid.UUID][]TagDTO, len(txIDs))
	if len(txIDs) == 0 {
		return result, nil
	}
	rows, err := s.q.ListTagsByTransactionIDs(ctx, sqlc.ListTagsByTransactionIDsParams{
		Column1: txIDs,
		UserID:  userID,
	})
	if err != nil {
		return nil, fmt.Errorf("load transaction tags: %w", err)
	}
	for _, r := range rows {
		result[r.TransactionID] = append(result[r.TransactionID], TagDTO{
			ID:    r.ID,
			Name:  r.Name,
			Color: r.Color.String,
		})
	}
	return result, nil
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

func toTxDTO(r sqlc.Transaction, tags []TagDTO) TransactionDTO {
	if tags == nil {
		tags = []TagDTO{}
	}
	return TransactionDTO{
		ID:              r.ID,
		AccountID:       fromNullUUID(r.AccountID),
		ToAccountID:     fromNullUUID(r.ToAccountID),
		CategoryID:      fromNullUUID(r.CategoryID),
		RecurringRuleID: fromNullUUID(r.RecurringRuleID),
		Type:            r.Type,
		Amount:          r.Amount.StringFixed(4),
		Currency:        strings.TrimSpace(r.Currency),
		ExchangeRate:    r.ExchangeRate.StringFixed(6),
		BaseAmount:      r.BaseAmount.StringFixed(4),
		TxDate:          r.TxDate.Time.Format("2006-01-02"),
		Note:            r.Note.String,
		Source:          r.Source,
		Tags:            tags,
		CreatedAt:       r.CreatedAt.Time,
		UpdatedAt:       r.UpdatedAt.Time,
	}
}

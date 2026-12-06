package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
)

var (
	ErrNotFound        = errors.New("resource not found")
	ErrResourceInUse   = errors.New("resource has linked transactions and cannot be deleted; archive instead")
	ErrDuplicateTag    = errors.New("tag name already exists")
	ErrInvalidInput    = errors.New("invalid input")
)

var validAccountTypes = map[string]bool{
	"CASH":        true,
	"BANK":        true,
	"CREDIT_CARD": true,
	"BROKERAGE":   true,
	"LOAN":        true,
}

var validCategoryTypes = map[string]bool{
	"EXPENSE": true,
	"INCOME":  true,
}

type AccountDTO struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Currency       string    `json:"currency"`
	InitialBalance string    `json:"initial_balance"`
	CurrentBalance string    `json:"current_balance"`
	IsArchived     bool      `json:"is_archived"`
	CreatedAt      time.Time `json:"created_at"`
}

type CategoryDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Icon      string    `json:"icon"`
	Color     string    `json:"color"`
	IsSystem  bool      `json:"is_system"`
	SortOrder int32     `json:"sort_order"`
}

type TagDTO struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Color string    `json:"color"`
}

type MetaService struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewMetaService(pool *pgxpool.Pool) *MetaService {
	return &MetaService{
		pool: pool,
		q:    sqlc.New(pool),
	}
}

type defaultCategorySeed struct {
	name  string
	ctype string
	icon  string
	color string
	order int32
}

var defaultCategories = []defaultCategorySeed{
	{"餐飲", "EXPENSE", "utensils", "#f59e0b", 1},
	{"交通", "EXPENSE", "car", "#3b82f6", 2},
	{"購物", "EXPENSE", "shopping-bag", "#ec4899", 3},
	{"居住", "EXPENSE", "home", "#8b5cf6", 4},
	{"娛樂", "EXPENSE", "gamepad-2", "#06b6d4", 5},
	{"醫療", "EXPENSE", "heart-pulse", "#ef4444", 6},
	{"教育", "EXPENSE", "book-open", "#10b981", 7},
	{"其他支出", "EXPENSE", "circle-ellipsis", "#64748b", 99},
	{"薪資", "INCOME", "briefcase", "#22c55e", 1},
	{"獎金", "INCOME", "gift", "#eab308", 2},
	{"投資收益", "INCOME", "trending-up", "#14b8a6", 3},
}

// SeedDefaultsForUser creates a default cash account and starter categories inside a transaction.
func (s *MetaService) SeedDefaultsForUser(ctx context.Context, userID uuid.UUID, baseCurrency string) error {
	if baseCurrency == "" {
		baseCurrency = "TWD"
	}
	baseCurrency = strings.ToUpper(strings.TrimSpace(baseCurrency))

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.q.WithTx(tx)
	if _, err := qtx.CreateAccount(ctx, sqlc.CreateAccountParams{
		ID:             uuid.New(),
		UserID:         userID,
		Name:           "現金錢包",
		Type:           "CASH",
		Currency:       baseCurrency,
		InitialBalance: decimal.Zero,
	}); err != nil {
		return fmt.Errorf("seed default account: %w", err)
	}

	for _, c := range defaultCategories {
		if _, err := qtx.CreateCategory(ctx, sqlc.CreateCategoryParams{
			ID:        uuid.New(),
			UserID:    uuid.NullUUID{UUID: userID, Valid: true},
			Name:      c.name,
			Type:      c.ctype,
			Icon:      pgtype.Text{String: c.icon, Valid: true},
			Color:     pgtype.Text{String: c.color, Valid: true},
			IsSystem:  true,
			SortOrder: c.order,
		}); err != nil {
			return fmt.Errorf("seed category %s: %w", c.name, err)
		}
	}

	return tx.Commit(ctx)
}

// --- Accounts ---

func (s *MetaService) ListAccounts(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]AccountDTO, error) {
	rows, err := s.q.ListAccountsWithBalanceByUser(ctx, sqlc.ListAccountsWithBalanceByUserParams{
		UserID:  userID,
		Column2: includeArchived,
	})
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	res := make([]AccountDTO, 0, len(rows))
	for _, r := range rows {
		res = append(res, AccountDTO{
			ID:             r.ID,
			Name:           r.Name,
			Type:           r.Type,
			Currency:       strings.TrimSpace(r.Currency),
			InitialBalance: r.InitialBalance.StringFixed(4),
			CurrentBalance: r.CurrentBalance.StringFixed(4),
			IsArchived:     r.IsArchived,
			CreatedAt:      r.CreatedAt.Time,
		})
	}
	return res, nil
}

func (s *MetaService) CreateAccount(ctx context.Context, userID uuid.UUID, name, accType, currency, initialBalanceStr string) (*AccountDTO, error) {
	name = strings.TrimSpace(name)
	accType = strings.ToUpper(strings.TrimSpace(accType))
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if name == "" || !validAccountTypes[accType] {
		return nil, fmt.Errorf("%w: invalid account name or type", ErrInvalidInput)
	}
	if currency == "" {
		currency = "TWD"
	}
	if len(currency) != 3 {
		return nil, fmt.Errorf("%w: currency must be a 3-letter ISO code", ErrInvalidInput)
	}

	initBal := decimal.Zero
	if strings.TrimSpace(initialBalanceStr) != "" {
		var err error
		initBal, err = decimal.NewFromString(strings.TrimSpace(initialBalanceStr))
		if err != nil {
			return nil, fmt.Errorf("%w: invalid initial_balance decimal", ErrInvalidInput)
		}
	}

	row, err := s.q.CreateAccount(ctx, sqlc.CreateAccountParams{
		ID:             uuid.New(),
		UserID:         userID,
		Name:           name,
		Type:           accType,
		Currency:       currency,
		InitialBalance: initBal,
	})
	if err != nil {
		return nil, fmt.Errorf("create account: %w", err)
	}

	return &AccountDTO{
		ID:             row.ID,
		Name:           row.Name,
		Type:           row.Type,
		Currency:       strings.TrimSpace(row.Currency),
		InitialBalance: row.InitialBalance.StringFixed(4),
		CurrentBalance: row.InitialBalance.StringFixed(4),
		IsArchived:     row.IsArchived,
		CreatedAt:      row.CreatedAt.Time,
	}, nil
}

func (s *MetaService) UpdateAccount(ctx context.Context, userID, accountID uuid.UUID, name, accType, currency, initialBalanceStr string, isArchived bool) (*AccountDTO, error) {
	name = strings.TrimSpace(name)
	accType = strings.ToUpper(strings.TrimSpace(accType))
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if name == "" || !validAccountTypes[accType] || len(currency) != 3 {
		return nil, fmt.Errorf("%w: invalid account fields", ErrInvalidInput)
	}

	initBal, err := decimal.NewFromString(strings.TrimSpace(initialBalanceStr))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid initial_balance decimal", ErrInvalidInput)
	}

	row, err := s.q.UpdateAccountByUserAndID(ctx, sqlc.UpdateAccountByUserAndIDParams{
		ID:             accountID,
		UserID:         userID,
		Name:           name,
		Type:           accType,
		Currency:       currency,
		InitialBalance: initBal,
		IsArchived:     isArchived,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update account: %w", err)
	}

	return &AccountDTO{
		ID:             row.ID,
		Name:           row.Name,
		Type:           row.Type,
		Currency:       strings.TrimSpace(row.Currency),
		InitialBalance: row.InitialBalance.StringFixed(4),
		CurrentBalance: row.InitialBalance.StringFixed(4),
		IsArchived:     row.IsArchived,
		CreatedAt:      row.CreatedAt.Time,
	}, nil
}

func (s *MetaService) DeleteAccount(ctx context.Context, userID, accountID uuid.UUID) error {
	if _, err := s.q.GetAccountByUserAndID(ctx, sqlc.GetAccountByUserAndIDParams{
		ID:     accountID,
		UserID: userID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("check account: %w", err)
	}

	txCount, err := s.q.CountTransactionsByAccount(ctx, sqlc.CountTransactionsByAccountParams{
		UserID:    userID,
		AccountID: uuid.NullUUID{UUID: accountID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("count account transactions: %w", err)
	}
	if txCount > 0 {
		return ErrResourceInUse
	}

	affected, err := s.q.DeleteAccountByUserAndID(ctx, sqlc.DeleteAccountByUserAndIDParams{
		ID:     accountID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Categories ---

func (s *MetaService) ListCategories(ctx context.Context, userID uuid.UUID, ctype string) ([]CategoryDTO, error) {
	ctype = strings.ToUpper(strings.TrimSpace(ctype))
	if ctype != "" && !validCategoryTypes[ctype] {
		return nil, fmt.Errorf("%w: type must be EXPENSE or INCOME", ErrInvalidInput)
	}

	rows, err := s.q.ListCategoriesByUser(ctx, sqlc.ListCategoriesByUserParams{
		UserID:  uuid.NullUUID{UUID: userID, Valid: true},
		Column2: ctype,
	})
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	res := make([]CategoryDTO, 0, len(rows))
	for _, r := range rows {
		res = append(res, CategoryDTO{
			ID:        r.ID,
			Name:      r.Name,
			Type:      r.Type,
			Icon:      r.Icon.String,
			Color:     r.Color.String,
			IsSystem:  r.IsSystem,
			SortOrder: r.SortOrder,
		})
	}
	return res, nil
}

func (s *MetaService) CreateCategory(ctx context.Context, userID uuid.UUID, name, ctype, icon, color string, sortOrder int32) (*CategoryDTO, error) {
	name = strings.TrimSpace(name)
	ctype = strings.ToUpper(strings.TrimSpace(ctype))
	if name == "" || !validCategoryTypes[ctype] {
		return nil, fmt.Errorf("%w: invalid category name or type", ErrInvalidInput)
	}

	row, err := s.q.CreateCategory(ctx, sqlc.CreateCategoryParams{
		ID:        uuid.New(),
		UserID:    uuid.NullUUID{UUID: userID, Valid: true},
		Name:      name,
		Type:      ctype,
		Icon:      pgtype.Text{String: strings.TrimSpace(icon), Valid: strings.TrimSpace(icon) != ""},
		Color:     pgtype.Text{String: strings.TrimSpace(color), Valid: strings.TrimSpace(color) != ""},
		IsSystem:  false,
		SortOrder: sortOrder,
	})
	if err != nil {
		return nil, fmt.Errorf("create category: %w", err)
	}
	return &CategoryDTO{
		ID:        row.ID,
		Name:      row.Name,
		Type:      row.Type,
		Icon:      row.Icon.String,
		Color:     row.Color.String,
		IsSystem:  row.IsSystem,
		SortOrder: row.SortOrder,
	}, nil
}

func (s *MetaService) UpdateCategory(ctx context.Context, userID, catID uuid.UUID, name, icon, color string, sortOrder int32) (*CategoryDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrInvalidInput)
	}

	row, err := s.q.UpdateCategoryByUserAndID(ctx, sqlc.UpdateCategoryByUserAndIDParams{
		ID:        catID,
		UserID:    uuid.NullUUID{UUID: userID, Valid: true},
		Name:      name,
		Icon:      pgtype.Text{String: strings.TrimSpace(icon), Valid: strings.TrimSpace(icon) != ""},
		Color:     pgtype.Text{String: strings.TrimSpace(color), Valid: strings.TrimSpace(color) != ""},
		SortOrder: sortOrder,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update category: %w", err)
	}
	return &CategoryDTO{
		ID:        row.ID,
		Name:      row.Name,
		Type:      row.Type,
		Icon:      row.Icon.String,
		Color:     row.Color.String,
		IsSystem:  row.IsSystem,
		SortOrder: row.SortOrder,
	}, nil
}

func (s *MetaService) DeleteCategory(ctx context.Context, userID, catID uuid.UUID) error {
	txCount, err := s.q.CountTransactionsByCategory(ctx, sqlc.CountTransactionsByCategoryParams{
		UserID:     userID,
		CategoryID: uuid.NullUUID{UUID: catID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("count category transactions: %w", err)
	}
	if txCount > 0 {
		return ErrResourceInUse
	}

	affected, err := s.q.DeleteCategoryByUserAndID(ctx, sqlc.DeleteCategoryByUserAndIDParams{
		ID:     catID,
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Tags ---

func (s *MetaService) ListTags(ctx context.Context, userID uuid.UUID) ([]TagDTO, error) {
	rows, err := s.q.ListTagsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	res := make([]TagDTO, 0, len(rows))
	for _, r := range rows {
		res = append(res, TagDTO{
			ID:    r.ID,
			Name:  r.Name,
			Color: r.Color.String,
		})
	}
	return res, nil
}

func (s *MetaService) CreateTag(ctx context.Context, userID uuid.UUID, name, color string) (*TagDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: tag name required", ErrInvalidInput)
	}

	row, err := s.q.CreateTag(ctx, sqlc.CreateTagParams{
		ID:     uuid.New(),
		UserID: userID,
		Name:   name,
		Color:  pgtype.Text{String: strings.TrimSpace(color), Valid: strings.TrimSpace(color) != ""},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicateTag
		}
		return nil, fmt.Errorf("create tag: %w", err)
	}
	return &TagDTO{
		ID:    row.ID,
		Name:  row.Name,
		Color: row.Color.String,
	}, nil
}

func (s *MetaService) DeleteTag(ctx context.Context, userID, tagID uuid.UUID) error {
	affected, err := s.q.DeleteTagByUserAndID(ctx, sqlc.DeleteTagByUserAndIDParams{
		ID:     tagID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

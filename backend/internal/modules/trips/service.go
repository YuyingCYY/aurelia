package trips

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
	ErrTripNotFound        = errors.New("trip not found")
	ErrTripSettled         = errors.New("trip is already settled; reopen before editing")
	ErrParticipantNotFound = errors.New("participant not found")
	ErrParticipantInUse    = errors.New("participant is referenced by existing expenses")
	ErrExpenseNotFound     = errors.New("trip expense not found")
	ErrSettlementNotFound  = errors.New("settlement record not found")
	ErrInvalidInput        = errors.New("invalid trip input")
)

type TripSummaryDTO struct {
	ID                  string  `json:"id"`
	Title               string  `json:"title"`
	Destination         string  `json:"destination"`
	StartDate           *string `json:"start_date,omitempty"`
	EndDate             *string `json:"end_date,omitempty"`
	BaseCurrency        string  `json:"base_currency"`
	Status              string  `json:"status"` // ACTIVE | SETTLED
	SettledAt           *string `json:"settled_at,omitempty"`
	LedgerTransactionID *string `json:"ledger_transaction_id,omitempty"`
	Note                string  `json:"note"`
	ParticipantCount    int     `json:"participant_count"`
	ExpenseCount        int     `json:"expense_count"`
	TotalExpense        string  `json:"total_expense"`
	MyShare             string  `json:"my_share"`
	CreatedAt           string  `json:"created_at"`
}

type ParticipantDTO struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsMe      bool   `json:"is_me"`
	SortOrder int16  `json:"sort_order"`
}

type ExpenseShareDTO struct {
	ParticipantID   string `json:"participant_id"`
	ParticipantName string `json:"participant_name"`
	ShareAmount     string `json:"share_amount"`
}

type TripExpenseDTO struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	Amount       string            `json:"amount"`
	Currency     string            `json:"currency"`
	ExchangeRate string            `json:"exchange_rate"`
	BaseAmount   string            `json:"base_amount"`
	PayerID      string            `json:"payer_id"`
	PayerName    string            `json:"payer_name"`
	SplitMode    string            `json:"split_mode"`
	TxDate       string            `json:"tx_date"`
	Note         string            `json:"note"`
	Shares       []ExpenseShareDTO `json:"shares"`
}

type PersistedSettlementDTO struct {
	ID                  string  `json:"id"`
	FromParticipantID   string  `json:"from_participant_id"`
	FromParticipantName string  `json:"from_participant_name"`
	ToParticipantID     string  `json:"to_participant_id"`
	ToParticipantName   string  `json:"to_participant_name"`
	Amount              string  `json:"amount"`
	Currency            string  `json:"currency"`
	IsPaid              bool    `json:"is_paid"`
	PaidAt              *string `json:"paid_at,omitempty"`
}

type TripDetailDTO struct {
	Trip         TripSummaryDTO           `json:"trip"`
	Participants []ParticipantDTO         `json:"participants"`
	Expenses     []TripExpenseDTO         `json:"expenses"`
	Preview      SettlementPreview        `json:"preview"`
	Settlements  []PersistedSettlementDTO `json:"settlements"`
}

type CreateParticipantInput struct {
	Name string `json:"name"`
	IsMe bool   `json:"is_me"`
}

type CreateTripInput struct {
	Title        string                   `json:"title"`
	Destination  string                   `json:"destination"`
	StartDate    string                   `json:"start_date"`
	EndDate      string                   `json:"end_date"`
	BaseCurrency string                   `json:"base_currency"`
	Note         string                   `json:"note"`
	Participants []CreateParticipantInput `json:"participants"`
}

type UpdateTripInput struct {
	Title       string `json:"title"`
	Destination string `json:"destination"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	Note        string `json:"note"`
}

type ExactShareInput struct {
	ParticipantID string `json:"participant_id"`
	Amount        string `json:"amount"`
}

type AddExpenseInput struct {
	Title          string            `json:"title"`
	Amount         string            `json:"amount"`
	Currency       string            `json:"currency"`
	ExchangeRate   string            `json:"exchange_rate"`
	PayerID        string            `json:"payer_id"`
	SplitMode      string            `json:"split_mode"` // EQUAL | EXACT
	ParticipantIDs []string          `json:"participant_ids"`
	ExactShares    []ExactShareInput `json:"exact_shares"`
	TxDate         string            `json:"tx_date"`
	Note           string            `json:"note"`
}

type Service struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		pool: pool,
		q:    sqlc.New(pool),
	}
}

func parseOptionalDate(raw string) (pgtype.Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return pgtype.Date{Valid: false}, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return pgtype.Date{}, fmt.Errorf("%w: invalid date %q (expected YYYY-MM-DD)", ErrInvalidInput, s)
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func formatOptionalDate(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format("2006-01-02")
	return &s
}

func (s *Service) ListTrips(ctx context.Context, userID uuid.UUID) ([]TripSummaryDTO, error) {
	rows, err := s.q.ListTripsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list trips: %w", err)
	}
	out := make([]TripSummaryDTO, 0, len(rows))
	for _, row := range rows {
		detail, err := s.buildTripDetail(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, detail.Trip)
	}
	return out, nil
}

func (s *Service) CreateTrip(ctx context.Context, userID uuid.UUID, in CreateTripInput) (*TripDetailDTO, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: 請輸入旅程標題", ErrInvalidInput)
	}
	startDate, err := parseOptionalDate(in.StartDate)
	if err != nil {
		return nil, err
	}
	endDate, err := parseOptionalDate(in.EndDate)
	if err != nil {
		return nil, err
	}
	if startDate.Valid && endDate.Valid && startDate.Time.After(endDate.Time) {
		return nil, fmt.Errorf("%w: 結束日期不可早於開始日期", ErrInvalidInput)
	}

	currency := strings.ToUpper(strings.TrimSpace(in.BaseCurrency))
	if len(currency) != 3 {
		currency = "TWD"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create trip tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	tripRow, err := qtx.CreateTrip(ctx, sqlc.CreateTripParams{
		ID:           uuid.New(),
		UserID:       userID,
		Title:        title,
		Destination:  strings.TrimSpace(in.Destination),
		StartDate:    startDate,
		EndDate:      endDate,
		BaseCurrency: currency,
		Note:         strings.TrimSpace(in.Note),
	})
	if err != nil {
		return nil, fmt.Errorf("create trip: %w", err)
	}

	// Clean & deduplicate initial participants; guarantee at least one "我" (is_me=true)
	seen := make(map[string]bool)
	cleaned := make([]CreateParticipantInput, 0, len(in.Participants)+1)
	hasMe := false
	for _, p := range in.Participants {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		isMe := p.IsMe && !hasMe
		if isMe {
			hasMe = true
		}
		cleaned = append(cleaned, CreateParticipantInput{Name: name, IsMe: isMe})
	}
	if !hasMe {
		if len(cleaned) == 0 {
			cleaned = append(cleaned, CreateParticipantInput{Name: "我", IsMe: true})
		} else {
			cleaned[0].IsMe = true
		}
	}

	for idx, p := range cleaned {
		if _, err := qtx.CreateTripParticipant(ctx, sqlc.CreateTripParticipantParams{
			ID:        uuid.New(),
			TripID:    tripRow.ID,
			Name:      p.Name,
			IsMe:      p.IsMe,
			SortOrder: int16(idx),
		}); err != nil {
			return nil, fmt.Errorf("create initial participant: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create trip: %w", err)
	}
	return s.GetTripDetail(ctx, userID, tripRow.ID)
}

func (s *Service) GetTripDetail(ctx context.Context, userID, tripID uuid.UUID) (*TripDetailDTO, error) {
	tripRow, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{
		ID:     tripID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, fmt.Errorf("get trip: %w", err)
	}
	return s.buildTripDetail(ctx, tripRow)
}

func (s *Service) UpdateTrip(ctx context.Context, userID, tripID uuid.UUID, in UpdateTripInput) (*TripDetailDTO, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: 請輸入旅程標題", ErrInvalidInput)
	}
	startDate, err := parseOptionalDate(in.StartDate)
	if err != nil {
		return nil, err
	}
	endDate, err := parseOptionalDate(in.EndDate)
	if err != nil {
		return nil, err
	}
	if startDate.Valid && endDate.Valid && startDate.Time.After(endDate.Time) {
		return nil, fmt.Errorf("%w: 結束日期不可早於開始日期", ErrInvalidInput)
	}

	row, err := s.q.UpdateTripByUserAndID(ctx, sqlc.UpdateTripByUserAndIDParams{
		ID:          tripID,
		UserID:      userID,
		Title:       title,
		Destination: strings.TrimSpace(in.Destination),
		StartDate:   startDate,
		EndDate:     endDate,
		Note:        strings.TrimSpace(in.Note),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, fmt.Errorf("update trip: %w", err)
	}
	return s.buildTripDetail(ctx, row)
}

func (s *Service) DeleteTrip(ctx context.Context, userID, tripID uuid.UUID) error {
	affected, err := s.q.DeleteTripByUserAndID(ctx, sqlc.DeleteTripByUserAndIDParams{
		ID:     tripID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete trip: %w", err)
	}
	if affected == 0 {
		return ErrTripNotFound
	}
	return nil
}

func (s *Service) AddParticipant(ctx context.Context, userID, tripID uuid.UUID, in CreateParticipantInput) (*ParticipantDTO, error) {
	tripRow, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{ID: tripID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, err
	}
	if tripRow.Status == "SETTLED" {
		return nil, ErrTripSettled
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: 請輸入旅伴名稱", ErrInvalidInput)
	}

	existing, err := s.q.ListTripParticipants(ctx, tripID)
	if err != nil {
		return nil, err
	}
	for _, p := range existing {
		if strings.EqualFold(p.Name, name) {
			return nil, fmt.Errorf("%w: 旅伴「%s」已存在", ErrInvalidInput, name)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if in.IsMe {
		if err := qtx.ClearTripParticipantIsMe(ctx, tripID); err != nil {
			return nil, err
		}
	}
	created, err := qtx.CreateTripParticipant(ctx, sqlc.CreateTripParticipantParams{
		ID:        uuid.New(),
		TripID:    tripID,
		Name:      name,
		IsMe:      in.IsMe,
		SortOrder: int16(len(existing)),
	})
	if err != nil {
		return nil, fmt.Errorf("add participant: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &ParticipantDTO{
		ID:        created.ID.String(),
		Name:      created.Name,
		IsMe:      created.IsMe,
		SortOrder: created.SortOrder,
	}, nil
}

func (s *Service) RemoveParticipant(ctx context.Context, userID, tripID, participantID uuid.UUID) error {
	tripRow, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{ID: tripID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTripNotFound
		}
		return err
	}
	if tripRow.Status == "SETTLED" {
		return ErrTripSettled
	}

	refs, err := s.q.CountParticipantExpenseRefs(ctx, sqlc.CountParticipantExpenseRefsParams{
		TripID:  tripID,
		PayerID: participantID,
	})
	if err != nil {
		return err
	}
	if refs > 0 {
		return ErrParticipantInUse
	}

	affected, err := s.q.DeleteTripParticipant(ctx, sqlc.DeleteTripParticipantParams{
		ID:     participantID,
		TripID: tripID,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrParticipantNotFound
	}
	return nil
}

func (s *Service) resolveExchangeRate(ctx context.Context, fromCurrency, toCurrency string) decimal.Decimal {
	if strings.EqualFold(fromCurrency, toCurrency) {
		return decimal.NewFromInt(1)
	}
	row, err := s.q.GetLatestFXRate(ctx, sqlc.GetLatestFXRateParams{
		BaseCurrency:  strings.ToUpper(fromCurrency),
		QuoteCurrency: strings.ToUpper(toCurrency),
	})
	if err == nil && row.Rate.IsPositive() {
		return row.Rate
	}
	return decimal.NewFromInt(1)
}

func (s *Service) AddExpense(ctx context.Context, userID, tripID uuid.UUID, in AddExpenseInput) (*TripDetailDTO, error) {
	tripRow, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{ID: tripID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, err
	}
	if tripRow.Status == "SETTLED" {
		return nil, ErrTripSettled
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: 請輸入花費項目名稱", ErrInvalidInput)
	}
	amt, err := decimal.NewFromString(strings.TrimSpace(in.Amount))
	if err != nil || !amt.IsPositive() {
		return nil, fmt.Errorf("%w: 花費金額必須大於 0", ErrInvalidInput)
	}

	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(currency) != 3 {
		currency = tripRow.BaseCurrency
	}

	fxRate := decimal.NewFromInt(1)
	if strings.TrimSpace(in.ExchangeRate) != "" {
		parsedRate, rErr := decimal.NewFromString(strings.TrimSpace(in.ExchangeRate))
		if rErr != nil || !parsedRate.IsPositive() {
			return nil, fmt.Errorf("%w: 匯率必須大於 0", ErrInvalidInput)
		}
		fxRate = parsedRate
	} else if !strings.EqualFold(currency, tripRow.BaseCurrency) {
		fxRate = s.resolveExchangeRate(ctx, currency, tripRow.BaseCurrency)
	}
	baseAmt := amt.Mul(fxRate).Round(4)

	txDate := time.Now()
	if strings.TrimSpace(in.TxDate) != "" {
		parsedDate, dErr := time.Parse("2006-01-02", strings.TrimSpace(in.TxDate))
		if dErr != nil {
			return nil, fmt.Errorf("%w: 消費日期格式錯誤 (YYYY-MM-DD)", ErrInvalidInput)
		}
		txDate = parsedDate
	}

	participants, err := s.q.ListTripParticipants(ctx, tripID)
	if err != nil {
		return nil, err
	}
	validPIDs := make(map[uuid.UUID]bool, len(participants))
	allPIDs := make([]uuid.UUID, 0, len(participants))
	for _, p := range participants {
		validPIDs[p.ID] = true
		allPIDs = append(allPIDs, p.ID)
	}

	payerID, err := uuid.Parse(strings.TrimSpace(in.PayerID))
	if err != nil || !validPIDs[payerID] {
		return nil, fmt.Errorf("%w: 請選擇有效的付款人", ErrInvalidInput)
	}

	splitMode := strings.ToUpper(strings.TrimSpace(in.SplitMode))
	if splitMode == "" {
		splitMode = "EQUAL"
	}
	if splitMode != "EQUAL" && splitMode != "EXACT" {
		return nil, fmt.Errorf("%w: 不支援的分攤方式 %q", ErrInvalidInput, splitMode)
	}

	var shares map[uuid.UUID]decimal.Decimal
	if splitMode == "EQUAL" {
		targetPIDs := allPIDs
		if len(in.ParticipantIDs) > 0 {
			seen := make(map[uuid.UUID]bool)
			targetPIDs = make([]uuid.UUID, 0, len(in.ParticipantIDs))
			for _, rawID := range in.ParticipantIDs {
				pid, pErr := uuid.Parse(strings.TrimSpace(rawID))
				if pErr != nil || !validPIDs[pid] {
					return nil, fmt.Errorf("%w: 分攤對象包含無效旅伴", ErrInvalidInput)
				}
				if !seen[pid] {
					seen[pid] = true
					targetPIDs = append(targetPIDs, pid)
				}
			}
		}
		shares, err = SplitEqual(baseAmt, targetPIDs, tripRow.BaseCurrency)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	} else {
		if len(in.ExactShares) == 0 {
			return nil, fmt.Errorf("%w: 自訂分攤需提供各旅伴金額", ErrInvalidInput)
		}
		shares = make(map[uuid.UUID]decimal.Decimal, len(in.ExactShares))
		sumShares := decimal.Zero
		for _, item := range in.ExactShares {
			pid, pErr := uuid.Parse(strings.TrimSpace(item.ParticipantID))
			if pErr != nil || !validPIDs[pid] {
				return nil, fmt.Errorf("%w: 分攤對象包含無效旅伴", ErrInvalidInput)
			}
			shAmt, aErr := decimal.NewFromString(strings.TrimSpace(item.Amount))
			if aErr != nil || shAmt.IsNegative() {
				return nil, fmt.Errorf("%w: 分攤金額不可為負數", ErrInvalidInput)
			}
			shares[pid] = shAmt.Round(4)
			sumShares = sumShares.Add(shares[pid])
		}
		if !sumShares.Round(4).Equal(baseAmt.Round(4)) {
			return nil, fmt.Errorf("%w: 各人分攤總和 (%s) 必須等於換算後總金額 (%s)", ErrExactShareMismatch, sumShares.StringFixed(2), baseAmt.StringFixed(2))
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	expID := uuid.New()
	if _, err := qtx.CreateTripExpense(ctx, sqlc.CreateTripExpenseParams{
		ID:           expID,
		TripID:       tripID,
		Title:        title,
		Amount:       amt.Round(4),
		Currency:     currency,
		ExchangeRate: fxRate.Round(6),
		BaseAmount:   baseAmt,
		PayerID:      payerID,
		SplitMode:    splitMode,
		TxDate:       pgtype.Date{Time: txDate, Valid: true},
		Note:         strings.TrimSpace(in.Note),
	}); err != nil {
		return nil, fmt.Errorf("insert trip expense: %w", err)
	}

	for pid, shareAmt := range shares {
		if err := qtx.CreateTripExpenseShare(ctx, sqlc.CreateTripExpenseShareParams{
			ExpenseID:     expID,
			ParticipantID: pid,
			ShareAmount:   shareAmt,
		}); err != nil {
			return nil, fmt.Errorf("insert trip expense share: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetTripDetail(ctx, userID, tripID)
}

func (s *Service) DeleteExpense(ctx context.Context, userID, tripID, expenseID uuid.UUID) (*TripDetailDTO, error) {
	tripRow, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{ID: tripID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, err
	}
	if tripRow.Status == "SETTLED" {
		return nil, ErrTripSettled
	}

	affected, err := s.q.DeleteTripExpense(ctx, sqlc.DeleteTripExpenseParams{
		ID:     expenseID,
		TripID: tripID,
	})
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrExpenseNotFound
	}
	return s.GetTripDetail(ctx, userID, tripID)
}

func (s *Service) SettleTrip(ctx context.Context, userID, tripID uuid.UUID) (*TripDetailDTO, error) {
	detail, err := s.GetTripDetail(ctx, userID, tripID)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := qtx.DeleteTripSettlements(ctx, tripID); err != nil {
		return nil, err
	}
	for _, tr := range detail.Preview.Transfers {
		amt, _ := decimal.NewFromString(tr.Amount)
		if _, err := qtx.CreateTripSettlement(ctx, sqlc.CreateTripSettlementParams{
			ID:                uuid.New(),
			TripID:            tripID,
			FromParticipantID: uuid.MustParse(tr.FromParticipantID),
			ToParticipantID:   uuid.MustParse(tr.ToParticipantID),
			Amount:            amt,
			Currency:          tr.Currency,
		}); err != nil {
			return nil, fmt.Errorf("persist trip settlement: %w", err)
		}
	}
	if _, err := qtx.MarkTripSettled(ctx, sqlc.MarkTripSettledParams{
		ID:     tripID,
		UserID: userID,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetTripDetail(ctx, userID, tripID)
}

func (s *Service) ReopenTrip(ctx context.Context, userID, tripID uuid.UUID) (*TripDetailDTO, error) {
	if _, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{ID: tripID, UserID: userID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := qtx.DeleteTripSettlements(ctx, tripID); err != nil {
		return nil, err
	}
	if _, err := qtx.ReopenTrip(ctx, sqlc.ReopenTripParams{
		ID:     tripID,
		UserID: userID,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetTripDetail(ctx, userID, tripID)
}

func (s *Service) ToggleSettlementPaid(ctx context.Context, userID, tripID, settlementID uuid.UUID, isPaid bool) (*PersistedSettlementDTO, error) {
	if _, err := s.q.GetTripByUserAndID(ctx, sqlc.GetTripByUserAndIDParams{ID: tripID, UserID: userID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTripNotFound
		}
		return nil, err
	}

	participants, err := s.q.ListTripParticipants(ctx, tripID)
	if err != nil {
		return nil, err
	}
	nameMap := make(map[uuid.UUID]string, len(participants))
	for _, p := range participants {
		nameMap[p.ID] = p.Name
	}

	row, err := s.q.UpdateTripSettlementPaid(ctx, sqlc.UpdateTripSettlementPaidParams{
		ID:     settlementID,
		TripID: tripID,
		IsPaid: isPaid,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSettlementNotFound
		}
		return nil, err
	}
	var paidAt *string
	if row.PaidAt.Valid {
		ts := row.PaidAt.Time.UTC().Format(time.RFC3339)
		paidAt = &ts
	}
	return &PersistedSettlementDTO{
		ID:                  row.ID.String(),
		FromParticipantID:   row.FromParticipantID.String(),
		FromParticipantName: nameMap[row.FromParticipantID],
		ToParticipantID:     row.ToParticipantID.String(),
		ToParticipantName:   nameMap[row.ToParticipantID],
		Amount:              row.Amount.StringFixed(4),
		Currency:            row.Currency,
		IsPaid:              row.IsPaid,
		PaidAt:              paidAt,
	}, nil
}

func (s *Service) buildTripDetail(ctx context.Context, tripRow sqlc.Trip) (*TripDetailDTO, error) {
	pRows, err := s.q.ListTripParticipants(ctx, tripRow.ID)
	if err != nil {
		return nil, err
	}
	eRows, err := s.q.ListTripExpenses(ctx, tripRow.ID)
	if err != nil {
		return nil, err
	}
	shareRows, err := s.q.ListTripExpenseSharesByTrip(ctx, tripRow.ID)
	if err != nil {
		return nil, err
	}
	settlementRows, err := s.q.ListTripSettlements(ctx, tripRow.ID)
	if err != nil {
		return nil, err
	}

	nameMap := make(map[uuid.UUID]string, len(pRows))
	participants := make([]ParticipantDTO, 0, len(pRows))
	calcParticipants := make([]ParticipantCalcInfo, 0, len(pRows))
	for _, p := range pRows {
		nameMap[p.ID] = p.Name
		participants = append(participants, ParticipantDTO{
			ID:        p.ID.String(),
			Name:      p.Name,
			IsMe:      p.IsMe,
			SortOrder: p.SortOrder,
		})
		calcParticipants = append(calcParticipants, ParticipantCalcInfo{
			ID:   p.ID,
			Name: p.Name,
			IsMe: p.IsMe,
		})
	}

	sharesByExpense := make(map[uuid.UUID][]sqlc.TripExpenseShare)
	for _, sr := range shareRows {
		sharesByExpense[sr.ExpenseID] = append(sharesByExpense[sr.ExpenseID], sr)
	}

	expenses := make([]TripExpenseDTO, 0, len(eRows))
	calcExpenses := make([]ExpenseCalcInput, 0, len(eRows))
	for _, e := range eRows {
		shMap := make(map[uuid.UUID]decimal.Decimal)
		shDTOs := make([]ExpenseShareDTO, 0)
		for _, sr := range sharesByExpense[e.ID] {
			shMap[sr.ParticipantID] = sr.ShareAmount
			shDTOs = append(shDTOs, ExpenseShareDTO{
				ParticipantID:   sr.ParticipantID.String(),
				ParticipantName: nameMap[sr.ParticipantID],
				ShareAmount:     sr.ShareAmount.StringFixed(4),
			})
		}
		expenses = append(expenses, TripExpenseDTO{
			ID:           e.ID.String(),
			Title:        e.Title,
			Amount:       e.Amount.StringFixed(4),
			Currency:     e.Currency,
			ExchangeRate: e.ExchangeRate.StringFixed(6),
			BaseAmount:   e.BaseAmount.StringFixed(4),
			PayerID:      e.PayerID.String(),
			PayerName:    nameMap[e.PayerID],
			SplitMode:    e.SplitMode,
			TxDate:       e.TxDate.Time.Format("2006-01-02"),
			Note:         e.Note,
			Shares:       shDTOs,
		})
		calcExpenses = append(calcExpenses, ExpenseCalcInput{
			PayerID:    e.PayerID,
			BaseAmount: e.BaseAmount,
			Shares:     shMap,
		})
	}

	preview := ComputeSettlement(calcParticipants, calcExpenses, tripRow.BaseCurrency)

	settlements := make([]PersistedSettlementDTO, 0, len(settlementRows))
	for _, sr := range settlementRows {
		var paidAt *string
		if sr.PaidAt.Valid {
			ts := sr.PaidAt.Time.UTC().Format(time.RFC3339)
			paidAt = &ts
		}
		settlements = append(settlements, PersistedSettlementDTO{
			ID:                  sr.ID.String(),
			FromParticipantID:   sr.FromParticipantID.String(),
			FromParticipantName: nameMap[sr.FromParticipantID],
			ToParticipantID:     sr.ToParticipantID.String(),
			ToParticipantName:   nameMap[sr.ToParticipantID],
			Amount:              sr.Amount.StringFixed(4),
			Currency:            sr.Currency,
			IsPaid:              sr.IsPaid,
			PaidAt:              paidAt,
		})
	}

	var settledAt *string
	if tripRow.SettledAt.Valid {
		ts := tripRow.SettledAt.Time.UTC().Format(time.RFC3339)
		settledAt = &ts
	}
	var ledgerTxID *string
	if tripRow.LedgerTransactionID.Valid {
		idStr := tripRow.LedgerTransactionID.UUID.String()
		ledgerTxID = &idStr
	}

	summary := TripSummaryDTO{
		ID:                  tripRow.ID.String(),
		Title:               tripRow.Title,
		Destination:         tripRow.Destination,
		StartDate:           formatOptionalDate(tripRow.StartDate),
		EndDate:             formatOptionalDate(tripRow.EndDate),
		BaseCurrency:        tripRow.BaseCurrency,
		Status:              tripRow.Status,
		SettledAt:           settledAt,
		LedgerTransactionID: ledgerTxID,
		Note:                tripRow.Note,
		ParticipantCount:    len(participants),
		ExpenseCount:        len(expenses),
		TotalExpense:        preview.TotalExpense,
		MyShare:             preview.MyShare,
		CreatedAt:           tripRow.CreatedAt.Time.UTC().Format(time.RFC3339),
	}

	return &TripDetailDTO{
		Trip:         summary,
		Participants: participants,
		Expenses:     expenses,
		Preview:      preview,
		Settlements:  settlements,
	}, nil
}

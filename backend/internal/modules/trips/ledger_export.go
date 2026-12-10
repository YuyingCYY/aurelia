package trips

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/transfer"
)

var (
	ErrTripNotSettled    = errors.New("trip must be settled before syncing to personal ledger")
	ErrTripAlreadySynced = errors.New("trip personal share has already been synced to ledger")
	ErrTripZeroMyShare   = errors.New("my share is zero; nothing to sync to personal ledger")
)

type SyncToLedgerInput struct {
	AccountID  string `json:"account_id"`
	CategoryID string `json:"category_id"`
	TxDate     string `json:"tx_date"`
	Note       string `json:"note"`
}

// SyncToLedger atomically books the authenticated user's true personal share (my_share)
// of a settled trip into the personal `transactions` ledger with source = 'TRIP_SPLIT'.
func (s *Service) SyncToLedger(ctx context.Context, userID, tripID uuid.UUID, in SyncToLedgerInput) (*TripDetailDTO, error) {
	detail, err := s.GetTripDetail(ctx, userID, tripID)
	if err != nil {
		return nil, err
	}
	if detail.Trip.Status != "SETTLED" {
		return nil, ErrTripNotSettled
	}
	if detail.Trip.LedgerTransactionID != nil && *detail.Trip.LedgerTransactionID != "" {
		return nil, ErrTripAlreadySynced
	}

	myShare, err := decimal.NewFromString(detail.Preview.MyShare)
	if err != nil || !myShare.IsPositive() {
		return nil, ErrTripZeroMyShare
	}

	var accountID uuid.NullUUID
	if rawAcc := strings.TrimSpace(in.AccountID); rawAcc != "" {
		parsed, pErr := uuid.Parse(rawAcc)
		if pErr != nil {
			return nil, fmt.Errorf("%w: invalid account_id", ErrInvalidInput)
		}
		accountID = uuid.NullUUID{UUID: parsed, Valid: true}
	}

	var categoryID uuid.NullUUID
	if rawCat := strings.TrimSpace(in.CategoryID); rawCat != "" {
		parsed, pErr := uuid.Parse(rawCat)
		if pErr != nil {
			return nil, fmt.Errorf("%w: invalid category_id", ErrInvalidInput)
		}
		categoryID = uuid.NullUUID{UUID: parsed, Valid: true}
	}

	txDate := time.Now()
	if rawDate := strings.TrimSpace(in.TxDate); rawDate != "" {
		parsed, dErr := time.Parse("2006-01-02", rawDate)
		if dErr != nil {
			return nil, fmt.Errorf("%w: invalid tx_date (YYYY-MM-DD)", ErrInvalidInput)
		}
		txDate = parsed
	} else if detail.Trip.EndDate != nil && *detail.Trip.EndDate != "" {
		if parsed, dErr := time.Parse("2006-01-02", *detail.Trip.EndDate); dErr == nil {
			txDate = parsed
		}
	}

	note := strings.TrimSpace(in.Note)
	if note == "" {
		if detail.Trip.Destination != "" {
			note = fmt.Sprintf("旅遊分帳結算：%s（%s）", detail.Trip.Title, detail.Trip.Destination)
		} else {
			note = fmt.Sprintf("旅遊分帳結算：%s", detail.Trip.Title)
		}
	}

	userBaseCurrency := detail.Trip.BaseCurrency
	if u, uErr := s.q.GetUserByID(ctx, userID); uErr == nil && len(strings.TrimSpace(u.BaseCurrency)) == 3 {
		userBaseCurrency = strings.ToUpper(strings.TrimSpace(u.BaseCurrency))
	}
	fxRate := s.resolveExchangeRate(ctx, detail.Trip.BaseCurrency, userBaseCurrency)
	baseAmount := myShare.Mul(fxRate).Round(4)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin sync ledger tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	txID := uuid.New()
	if _, err := qtx.CreateTransaction(ctx, sqlc.CreateTransactionParams{
		ID:           txID,
		UserID:       userID,
		AccountID:    accountID,
		ToAccountID:  uuid.NullUUID{},
		CategoryID:   categoryID,
		Type:         "EXPENSE",
		Amount:       myShare.Round(4),
		Currency:     detail.Trip.BaseCurrency,
		ExchangeRate: fxRate.Round(6),
		BaseAmount:   baseAmount,
		TxDate:       pgtype.Date{Time: txDate, Valid: true},
		Note:         pgtype.Text{String: note, Valid: true},
		Source:       "TRIP_SPLIT",
	}); err != nil {
		return nil, fmt.Errorf("create personal trip transaction: %w", err)
	}

	if err := qtx.LinkTripLedgerTransaction(ctx, sqlc.LinkTripLedgerTransactionParams{
		ID:                  tripID,
		UserID:              userID,
		LedgerTransactionID: uuid.NullUUID{UUID: txID, Valid: true},
	}); err != nil {
		return nil, fmt.Errorf("link trip ledger transaction: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit sync ledger tx: %w", err)
	}
	return s.GetTripDetail(ctx, userID, tripID)
}

// ExportTripCSV streams a UTF-8 BOM CSV with CWE-1236 formula-injection protection containing
// the trip's expenses and minimal greedy settlement transfers.
func (s *Service) ExportTripCSV(ctx context.Context, userID, tripID uuid.UUID, w io.Writer) (string, error) {
	detail, err := s.GetTripDetail(ctx, userID, tripID)
	if err != nil {
		return "", err
	}

	// Write UTF-8 BOM so Excel opens Traditional Chinese cleanly
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return "", err
	}

	cw := csv.NewWriter(w)
	writeRow := func(cols ...string) error {
		escaped := make([]string, len(cols))
		for i, c := range cols {
			escaped[i] = transfer.EscapeCSVFormula(c)
		}
		return cw.Write(escaped)
	}

	_ = writeRow("旅程標題", detail.Trip.Title, "地點", detail.Trip.Destination, "主幣別", detail.Trip.BaseCurrency, "總花費", detail.Preview.TotalExpense, "我的真實花費", detail.Preview.MyShare)
	_ = writeRow("")
	_ = writeRow("日期", "消費項目", "原幣金額", "原幣別", "匯率", "換算金額", "主幣別", "代墊付款人", "分攤方式", "備註")
	for _, exp := range detail.Expenses {
		if err := writeRow(
			exp.TxDate,
			exp.Title,
			exp.Amount,
			exp.Currency,
			exp.ExchangeRate,
			exp.BaseAmount,
			detail.Trip.BaseCurrency,
			exp.PayerName,
			exp.SplitMode,
			exp.Note,
		); err != nil {
			return "", err
		}
	}

	_ = writeRow("")
	_ = writeRow("結算轉帳", "轉出人", "轉入人", "金額", "幣別", "收付款狀態")
	if detail.Trip.Status == "SETTLED" && len(detail.Settlements) > 0 {
		for _, st := range detail.Settlements {
			statusLabel := "待轉帳"
			if st.IsPaid {
				statusLabel = "已轉帳"
			}
			_ = writeRow("FINAL", st.FromParticipantName, st.ToParticipantName, st.Amount, st.Currency, statusLabel)
		}
	} else {
		for _, tr := range detail.Preview.Transfers {
			_ = writeRow("PREVIEW", tr.FromParticipantName, tr.ToParticipantName, tr.Amount, tr.Currency, "預覽")
		}
	}

	cw.Flush()
	if err := cw.Error(); err != nil {
		return "", err
	}
	return fmt.Sprintf("aurelia-trip-%s.csv", detail.Trip.ID[:8]), nil
}

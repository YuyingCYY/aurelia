package transfer

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

const (
	MaxImportCSVBytes = 2 * 1024 * 1024 // 2MB cap to stay safely within 1GB host RAM budget
	MaxImportRows     = 5000
)

var (
	ErrInvalidCSV             = errors.New("invalid csv format")
	ErrImportValidationFailed = errors.New("csv contains invalid rows; batch import rolled back")
)

type ImportPreviewRow struct {
	RowNumber    int    `json:"row_number"`
	TxDate       string `json:"tx_date"`
	Type         string `json:"type"`
	Amount       string `json:"amount"`
	Currency     string `json:"currency"`
	CategoryName string `json:"category_name"`
	Note         string `json:"note"`
	Status       string `json:"status"` // VALID | DUPLICATE | ERROR
	ErrorMessage string `json:"error_message,omitempty"`
}

type ImportPreviewResult struct {
	Headers        []string           `json:"headers"`
	Mapping        ColumnMapping      `json:"mapping"`
	Rows           []ImportPreviewRow `json:"rows"`
	TotalRows      int                `json:"total_rows"`
	ValidCount     int                `json:"valid_count"`
	DuplicateCount int                `json:"duplicate_count"`
	ErrorCount     int                `json:"error_count"`
}

type ImportCommitResult struct {
	ImportedCount  int `json:"imported_count"`
	DuplicateCount int `json:"duplicate_count"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// StreamExportTransactionsCSV streams a user's transactions directly to w row-by-row
// with UTF-8 BOM and CSV Formula Injection neutralization to avoid OOM on low-RAM hosts.
func (s *Service) StreamExportTransactionsCSV(ctx context.Context, userID uuid.UUID, startDate, endDate string, w io.Writer) error {
	query := `
SELECT t.tx_date, t.type, t.amount, t.currency, t.exchange_rate, t.base_amount,
       COALESCE(a.name, '') AS account_name,
       COALESCE(c.name, '') AS category_name,
       t.source,
       COALESCE(t.note, '') AS note
FROM transactions t
LEFT JOIN accounts a ON a.id = t.account_id
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.user_id = $1
  AND ($2::DATE IS NULL OR t.tx_date >= $2::DATE)
  AND ($3::DATE IS NULL OR t.tx_date <= $3::DATE)
ORDER BY t.tx_date DESC, t.created_at DESC`

	var startArg, endArg any
	if strings.TrimSpace(startDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(startDate)); err != nil {
			return fmt.Errorf("%w: start_date must be YYYY-MM-DD", ErrInvalidCSV)
		}
		startArg = strings.TrimSpace(startDate)
	}
	if strings.TrimSpace(endDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(endDate)); err != nil {
			return fmt.Errorf("%w: end_date must be YYYY-MM-DD", ErrInvalidCSV)
		}
		endArg = strings.TrimSpace(endDate)
	}

	rows, err := s.pool.Query(ctx, query, userID, startArg, endArg)
	if err != nil {
		return fmt.Errorf("query transactions for export: %w", err)
	}
	defer rows.Close()

	if _, err := w.Write(UTF8BOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{
		"tx_date", "type", "amount", "currency", "exchange_rate", "base_amount",
		"account", "category", "source", "note",
	}); err != nil {
		return err
	}

	count := 0
	for rows.Next() {
		var (
			txDate       time.Time
			txType       string
			amount       decimal.Decimal
			currency     string
			exchangeRate decimal.Decimal
			baseAmount   decimal.Decimal
			accountName  string
			categoryName string
			source       string
			note         string
		)
		if err := rows.Scan(
			&txDate, &txType, &amount, &currency, &exchangeRate, &baseAmount,
			&accountName, &categoryName, &source, &note,
		); err != nil {
			return fmt.Errorf("scan transaction export row: %w", err)
		}
		if err := cw.Write([]string{
			txDate.Format("2006-01-02"),
			txType,
			amount.StringFixed(4),
			strings.TrimSpace(currency),
			exchangeRate.StringFixed(6),
			baseAmount.StringFixed(4),
			EscapeCSVFormula(accountName),
			EscapeCSVFormula(categoryName),
			source,
			EscapeCSVFormula(note),
		}); err != nil {
			return err
		}
		count++
		if count%200 == 0 {
			cw.Flush()
			if err := cw.Error(); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

// StreamExportStocksCSV streams a user's stock transactions directly to w row-by-row.
func (s *Service) StreamExportStocksCSV(ctx context.Context, userID uuid.UUID, w io.Writer) error {
	query := `
SELECT st.tx_date, st.symbol, ss.market, ss.name, st.action,
       st.shares, st.price, st.fee, st.tax, st.total_amount, st.currency,
       COALESCE(st.note, '') AS note
FROM stock_transactions st
JOIN stock_securities ss ON ss.symbol = st.symbol
WHERE st.user_id = $1
ORDER BY st.tx_date DESC, st.created_at DESC`

	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("query stock transactions for export: %w", err)
	}
	defer rows.Close()

	if _, err := w.Write(UTF8BOM); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{
		"tx_date", "symbol", "market", "security_name", "action",
		"shares", "price", "fee", "tax", "total_amount", "currency", "note",
	}); err != nil {
		return err
	}

	count := 0
	for rows.Next() {
		var (
			txDate       time.Time
			symbol       string
			market       string
			securityName string
			action       string
			shares       decimal.Decimal
			price        decimal.Decimal
			fee          decimal.Decimal
			tax          decimal.Decimal
			totalAmount  decimal.Decimal
			currency     string
			note         string
		)
		if err := rows.Scan(
			&txDate, &symbol, &market, &securityName, &action,
			&shares, &price, &fee, &tax, &totalAmount, &currency, &note,
		); err != nil {
			return fmt.Errorf("scan stock export row: %w", err)
		}
		if err := cw.Write([]string{
			txDate.Format("2006-01-02"),
			EscapeCSVFormula(symbol),
			market,
			EscapeCSVFormula(securityName),
			action,
			shares.StringFixed(6),
			price.StringFixed(4),
			fee.StringFixed(4),
			tax.StringFixed(4),
			totalAmount.StringFixed(4),
			strings.TrimSpace(currency),
			EscapeCSVFormula(note),
		}); err != nil {
			return err
		}
		count++
		if count%200 == 0 {
			cw.Flush()
			if err := cw.Error(); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

func (s *Service) loadExistingFingerprints(ctx context.Context, userID uuid.UUID) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT tx_date, type, amount, COALESCE(note, '') FROM transactions WHERE user_id = $1`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("load existing fingerprints: %w", err)
	}
	defer rows.Close()

	fps := make(map[string]bool)
	for rows.Next() {
		var (
			d    time.Time
			t    string
			amt  decimal.Decimal
			note string
		)
		if err := rows.Scan(&d, &t, &amt, &note); err != nil {
			return nil, err
		}
		fps[TransactionFingerprint(d.Format("2006-01-02"), t, amt.StringFixed(4), note)] = true
	}
	return fps, rows.Err()
}

func parseDateFlexible(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02", "2006/01/02", "2006/1/2", "2006-1-2"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("無效日期格式 %q（需為 YYYY-MM-DD 或 YYYY/MM/DD）", s)
}

func normalizeImportType(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch s {
	case "", "EXPENSE", "支出", "OUT":
		return "EXPENSE", nil
	case "INCOME", "收入", "IN":
		return "INCOME", nil
	default:
		return "", fmt.Errorf("不支援的交易類型 %q（僅支援 EXPENSE/支出 或 INCOME/收入）", raw)
	}
}

func parseCSVRecords(csvText string) ([]string, [][]string, error) {
	cleaned := strings.TrimPrefix(csvText, "\uFEFF")
	if strings.TrimSpace(cleaned) == "" {
		return nil, nil, fmt.Errorf("%w: csv content is empty", ErrInvalidCSV)
	}
	r := csv.NewReader(strings.NewReader(cleaned))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true

	all, err := r.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidCSV, err)
	}
	if len(all) < 2 {
		return nil, nil, fmt.Errorf("%w: csv must contain header and at least one data row", ErrInvalidCSV)
	}
	if len(all)-1 > MaxImportRows {
		return nil, nil, fmt.Errorf("%w: exceeds maximum %d rows per import", ErrInvalidCSV, MaxImportRows)
	}
	headers := make([]string, len(all[0]))
	for i, h := range all[0] {
		headers[i] = strings.TrimSpace(h)
	}
	return headers, all[1:], nil
}

func (s *Service) PreviewTransactionsCSV(ctx context.Context, userID uuid.UUID, csvText string, mapping *ColumnMapping) (*ImportPreviewResult, error) {
	headers, dataRows, err := parseCSVRecords(csvText)
	if err != nil {
		return nil, err
	}

	resolvedMap := GuessColumnMapping(headers)
	if mapping != nil {
		if mapping.DateCol != "" {
			resolvedMap.DateCol = mapping.DateCol
		}
		if mapping.AmountCol != "" {
			resolvedMap.AmountCol = mapping.AmountCol
		}
		if mapping.TypeCol != "" {
			resolvedMap.TypeCol = mapping.TypeCol
		}
		if mapping.CurrencyCol != "" {
			resolvedMap.CurrencyCol = mapping.CurrencyCol
		}
		if mapping.CategoryCol != "" {
			resolvedMap.CategoryCol = mapping.CategoryCol
		}
		if mapping.NoteCol != "" {
			resolvedMap.NoteCol = mapping.NoteCol
		}
	}

	colIdx := make(map[string]int, len(headers))
	for i, h := range headers {
		colIdx[h] = i
	}
	cell := func(row []string, colName string) string {
		if colName == "" {
			return ""
		}
		idx, ok := colIdx[colName]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	existingFPs, err := s.loadExistingFingerprints(ctx, userID)
	if err != nil {
		return nil, err
	}
	batchFPs := make(map[string]bool)

	res := &ImportPreviewResult{
		Headers:   headers,
		Mapping:   resolvedMap,
		Rows:      make([]ImportPreviewRow, 0, len(dataRows)),
		TotalRows: len(dataRows),
	}

	for i, row := range dataRows {
		item := ImportPreviewRow{
			RowNumber:    i + 2, // 1-based header is row 1
			CategoryName: cell(row, resolvedMap.CategoryCol),
			Note:         cell(row, resolvedMap.NoteCol),
			Currency:     strings.ToUpper(cell(row, resolvedMap.CurrencyCol)),
		}
		if item.Currency == "" {
			item.Currency = "TWD"
		}

		// Date validation
		rawDate := cell(row, resolvedMap.DateCol)
		parsedDate, err := parseDateFlexible(rawDate)
		if err != nil {
			item.TxDate = rawDate
			item.Status = "ERROR"
			item.ErrorMessage = err.Error()
			res.ErrorCount++
			res.Rows = append(res.Rows, item)
			continue
		}
		item.TxDate = parsedDate.Format("2006-01-02")

		// Type validation
		txType, err := normalizeImportType(cell(row, resolvedMap.TypeCol))
		if err != nil {
			item.Status = "ERROR"
			item.ErrorMessage = err.Error()
			res.ErrorCount++
			res.Rows = append(res.Rows, item)
			continue
		}
		item.Type = txType

		// Amount validation (strip thousands commas)
		rawAmt := strings.ReplaceAll(cell(row, resolvedMap.AmountCol), ",", "")
		amtDec, err := decimal.NewFromString(rawAmt)
		if err != nil || !amtDec.IsPositive() {
			item.Amount = rawAmt
			item.Status = "ERROR"
			item.ErrorMessage = fmt.Sprintf("金額必須為正數，收到 %q", rawAmt)
			res.ErrorCount++
			res.Rows = append(res.Rows, item)
			continue
		}
		item.Amount = amtDec.Round(4).StringFixed(4)

		if len(item.Currency) != 3 {
			item.Status = "ERROR"
			item.ErrorMessage = fmt.Sprintf("幣別須為 3 碼 ISO 代碼，收到 %q", item.Currency)
			res.ErrorCount++
			res.Rows = append(res.Rows, item)
			continue
		}

		fp := TransactionFingerprint(item.TxDate, item.Type, item.Amount, item.Note)
		if existingFPs[fp] || batchFPs[fp] {
			item.Status = "DUPLICATE"
			res.DuplicateCount++
		} else {
			batchFPs[fp] = true
			item.Status = "VALID"
			res.ValidCount++
		}
		res.Rows = append(res.Rows, item)
	}

	return res, nil
}

// CommitTransactionsCSV imports all VALID non-duplicate rows atomically in a single DB transaction.
// If ANY row has a format error, the entire batch is rejected without partial writes.
func (s *Service) CommitTransactionsCSV(
	ctx context.Context,
	userID uuid.UUID,
	accountID *uuid.UUID,
	csvText string,
	mapping *ColumnMapping,
) (*ImportCommitResult, error) {
	preview, err := s.PreviewTransactionsCSV(ctx, userID, csvText, mapping)
	if err != nil {
		return nil, err
	}
	if preview.ErrorCount > 0 {
		return nil, fmt.Errorf("%w: %d invalid row(s) detected", ErrImportValidationFailed, preview.ErrorCount)
	}

	// Build user category name -> ID lookup for auto-matching
	catRows, err := s.pool.Query(ctx, `SELECT id, name, type FROM categories WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("load categories for import: %w", err)
	}
	catByKey := make(map[string]uuid.UUID)
	for catRows.Next() {
		var id uuid.UUID
		var name, ctype string
		if err := catRows.Scan(&id, &name, &ctype); err == nil {
			catByKey[ctype+"|"+strings.ToLower(strings.TrimSpace(name))] = id
		}
	}
	catRows.Close()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin import tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	imported := 0
	for _, r := range preview.Rows {
		if r.Status != "VALID" {
			continue
		}
		var catID any
		if r.CategoryName != "" {
			if id, ok := catByKey[r.Type+"|"+strings.ToLower(strings.TrimSpace(r.CategoryName))]; ok {
				catID = id
			}
		}
		var accID any
		if accountID != nil {
			accID = *accountID
		}

		amt, _ := decimal.NewFromString(r.Amount)
		if _, err := tx.Exec(ctx, `
INSERT INTO transactions (
    id, user_id, account_id, category_id, type, amount, currency, exchange_rate, base_amount, tx_date, note, source
)
VALUES ($1, $2, $3, $4, $5, $6, $7, 1.000000, $6, $8::DATE, $9, 'IMPORT')`,
			uuid.New(), userID, accID, catID, r.Type, amt, r.Currency, r.TxDate, r.Note,
		); err != nil {
			return nil, fmt.Errorf("insert imported row %d: %w", r.RowNumber, err)
		}
		imported++
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit import tx: %w", err)
	}

	return &ImportCommitResult{
		ImportedCount:  imported,
		DuplicateCount: preview.DuplicateCount,
	}, nil
}

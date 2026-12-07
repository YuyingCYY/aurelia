package portfolio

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

type StockTxDTO struct {
	ID          uuid.UUID `json:"id"`
	Symbol      string    `json:"symbol"`
	Action      string    `json:"action"`
	Shares      string    `json:"shares"`
	Price       string    `json:"price"`
	Fee         string    `json:"fee"`
	Tax         string    `json:"tax"`
	TotalAmount string    `json:"total_amount"`
	Currency    string    `json:"currency"`
	TxDate      string    `json:"tx_date"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

type HoldingDTO struct {
	Symbol         string  `json:"symbol"`
	Market         string  `json:"market"`
	Name           string  `json:"name"`
	Currency       string  `json:"currency"`
	Sector         string  `json:"sector"`
	HeldShares     string  `json:"held_shares"`
	AvgCost        string  `json:"avg_cost"`
	CostBasis      string  `json:"cost_basis"`
	RealizedPnL    string  `json:"realized_pnl"`
	TotalDividends string  `json:"total_dividends"`
	LatestPrice    *string `json:"latest_price,omitempty"`
	PriceDate      *string `json:"price_date,omitempty"`
	IsStale        bool    `json:"is_stale"`
	ChangePercent  *string `json:"change_percent,omitempty"`
	MarketValue    *string `json:"market_value,omitempty"`
	UnrealizedPnL  *string `json:"unrealized_pnl,omitempty"`
	ReturnPercent  *string `json:"return_percent,omitempty"`
}

type HoldingDetailDTO struct {
	Holding      HoldingDTO   `json:"holding"`
	Transactions []StockTxDTO `json:"transactions"`
}

type WatchlistItemDTO struct {
	Symbol        string  `json:"symbol"`
	Market        string  `json:"market"`
	Name          string  `json:"name"`
	Currency      string  `json:"currency"`
	Sector        string  `json:"sector"`
	LatestPrice   *string `json:"latest_price,omitempty"`
	ChangePercent *string `json:"change_percent,omitempty"`
}

type CreateStockTxInput struct {
	Symbol       string
	Market       string
	SecurityName string
	Sector       string
	Action       string
	Shares       string
	Price        string
	Fee          string
	Tax          string
	TotalAmount  string
	Currency     string
	TxDate       string
	Note         string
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

// NormalizeSymbol trims, uppercases, and automatically appends ".TW" for Taiwan stocks
// when the user omits a market suffix (e.g. "2330" -> "2330.TW"), while preserving explicit
// suffixes such as ".TW" or ".TWO".
func NormalizeSymbol(symbol, market string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if s == "" {
		return ""
	}
	if strings.ToUpper(strings.TrimSpace(market)) == "TW" && !strings.Contains(s, ".") {
		return s + ".TW"
	}
	return s
}

func normalizeMarketAndCurrency(market, currency string) (string, string, error) {
	m := strings.ToUpper(strings.TrimSpace(market))
	if m != "TW" && m != "US" {
		return "", "", fmt.Errorf("%w: market must be TW or US", ErrInvalidInput)
	}
	c := strings.ToUpper(strings.TrimSpace(currency))
	if c == "" {
		if m == "TW" {
			c = "TWD"
		} else {
			c = "USD"
		}
	}
	if len(c) != 3 {
		return "", "", fmt.Errorf("%w: currency must be 3-letter ISO code", ErrInvalidInput)
	}
	return m, c, nil
}

func parseNonNegativeDecimal(raw string) (decimal.Decimal, error) {
	if strings.TrimSpace(raw) == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || d.IsNegative() {
		return decimal.Zero, fmt.Errorf("%w: must be a non-negative decimal", ErrInvalidInput)
	}
	return d, nil
}

// CreateTransaction atomically inserts a stock transaction and validates full chronological
// position integrity (preventing oversell even for backdated trades).
func (s *Service) CreateTransaction(ctx context.Context, userID uuid.UUID, in CreateStockTxInput) (*StockTxDTO, error) {
	market, currency, err := normalizeMarketAndCurrency(in.Market, in.Currency)
	if err != nil {
		return nil, err
	}
	symbol := NormalizeSymbol(in.Symbol, market)
	if symbol == "" {
		return nil, fmt.Errorf("%w: symbol is required", ErrInvalidInput)
	}
	action := strings.ToUpper(strings.TrimSpace(in.Action))
	if action != "BUY" && action != "SELL" && action != "DIVIDEND" && action != "STOCK_DIVIDEND" && action != "SPLIT" {
		return nil, fmt.Errorf("%w: unsupported action %q", ErrInvalidAction, action)
	}

	shares, err := parseNonNegativeDecimal(in.Shares)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid shares", ErrInvalidInput)
	}
	price, err := parseNonNegativeDecimal(in.Price)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid price", ErrInvalidInput)
	}
	fee, err := parseNonNegativeDecimal(in.Fee)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid fee", ErrInvalidInput)
	}
	tax, err := parseNonNegativeDecimal(in.Tax)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid tax", ErrInvalidInput)
	}

	var totalAmount decimal.Decimal
	if strings.TrimSpace(in.TotalAmount) != "" {
		totalAmount, err = parseNonNegativeDecimal(in.TotalAmount)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid total_amount", ErrInvalidInput)
		}
	} else {
		switch action {
		case "BUY":
			totalAmount = shares.Mul(price).Add(fee).Add(tax).Round(4)
		case "SELL":
			totalAmount = shares.Mul(price).Sub(fee).Sub(tax).Round(4)
		default:
			totalAmount = shares.Mul(price).Round(4)
		}
	}

	txDate, err := time.Parse("2006-01-02", strings.TrimSpace(in.TxDate))
	if err != nil {
		return nil, fmt.Errorf("%w: tx_date must be YYYY-MM-DD", ErrInvalidInput)
	}

	secName := strings.TrimSpace(in.SecurityName)
	if secName == "" {
		secName = symbol
	}

	dbTx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin stock tx: %w", err)
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	qtx := s.q.WithTx(dbTx)
	if _, err := qtx.UpsertStockSecurity(ctx, sqlc.UpsertStockSecurityParams{
		Symbol:   symbol,
		Market:   market,
		Name:     secName,
		Currency: currency,
		Sector:   pgtype.Text{String: strings.TrimSpace(in.Sector), Valid: strings.TrimSpace(in.Sector) != ""},
	}); err != nil {
		return nil, fmt.Errorf("upsert security: %w", err)
	}

	created, err := qtx.CreateStockTransaction(ctx, sqlc.CreateStockTransactionParams{
		ID:          uuid.New(),
		UserID:      userID,
		Symbol:      symbol,
		Action:      action,
		Shares:      shares,
		Price:       price,
		Fee:         fee,
		Tax:         tax,
		TotalAmount: totalAmount,
		Currency:    currency,
		TxDate:      pgtype.Date{Time: txDate, Valid: true},
		Note:        pgtype.Text{String: strings.TrimSpace(in.Note), Valid: strings.TrimSpace(in.Note) != ""},
	})
	if err != nil {
		return nil, fmt.Errorf("insert stock tx: %w", err)
	}

	// Replay full symbol history inside transaction to enforce zero-oversell invariant
	rows, err := qtx.ListStockTransactionsByUserAndSymbol(ctx, sqlc.ListStockTransactionsByUserAndSymbolParams{
		UserID: userID,
		Symbol: symbol,
	})
	if err != nil {
		return nil, fmt.Errorf("list symbol trades for validation: %w", err)
	}
	if _, err := ReplayWeightedAverageCost(rowsToTradeEvents(rows), nil); err != nil {
		return nil, err
	}

	if err := dbTx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit stock tx: %w", err)
	}

	dto := toStockTxDTO(created)
	return &dto, nil
}

// DeleteTransaction deletes a stock transaction atomically while ensuring remaining trades remain valid.
func (s *Service) DeleteTransaction(ctx context.Context, userID, txID uuid.UUID) error {
	dbTx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete stock tx: %w", err)
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	qtx := s.q.WithTx(dbTx)
	existing, err := qtx.GetStockTransactionByUserAndID(ctx, sqlc.GetStockTransactionByUserAndIDParams{
		ID:     txID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("get stock tx: %w", err)
	}

	if _, err := qtx.DeleteStockTransactionByUserAndID(ctx, sqlc.DeleteStockTransactionByUserAndIDParams{
		ID:     txID,
		UserID: userID,
	}); err != nil {
		return fmt.Errorf("delete stock tx: %w", err)
	}

	rows, err := qtx.ListStockTransactionsByUserAndSymbol(ctx, sqlc.ListStockTransactionsByUserAndSymbolParams{
		UserID: userID,
		Symbol: existing.Symbol,
	})
	if err != nil {
		return fmt.Errorf("revalidate symbol trades: %w", err)
	}
	if _, err := ReplayWeightedAverageCost(rowsToTradeEvents(rows), nil); err != nil {
		return err
	}

	return dbTx.Commit(ctx)
}

func (s *Service) ListHoldings(ctx context.Context, userID uuid.UUID, market string, includeClosed bool) ([]HoldingDTO, error) {
	market = strings.ToUpper(strings.TrimSpace(market))
	if market == "ALL" {
		market = ""
	}
	if market != "" && market != "TW" && market != "US" {
		return nil, fmt.Errorf("%w: market must be ALL, TW, or US", ErrInvalidInput)
	}

	rows, err := s.q.ListStockTransactionsByUser(ctx, sqlc.ListStockTransactionsByUserParams{
		UserID:  userID,
		Column2: market,
	})
	if err != nil {
		return nil, fmt.Errorf("list stock transactions: %w", err)
	}

	type grouped struct {
		market   string
		name     string
		currency string
		sector   string
		events   []TradeEvent
	}
	order := make([]string, 0)
	bySymbol := make(map[string]*grouped)
	for _, r := range rows {
		g, exists := bySymbol[r.Symbol]
		if !exists {
			g = &grouped{
				market:   r.Market,
				name:     r.SecurityName,
				currency: strings.TrimSpace(r.Currency),
				sector:   r.Sector.String,
			}
			bySymbol[r.Symbol] = g
			order = append(order, r.Symbol)
		}
		g.events = append(g.events, TradeEvent{
			Action:      r.Action,
			Shares:      r.Shares,
			Price:       r.Price,
			Fee:         r.Fee,
			Tax:         r.Tax,
			TotalAmount: r.TotalAmount,
		})
	}

	priceMap, err := s.loadLatestPrices(ctx, order)
	if err != nil {
		return nil, err
	}

	res := make([]HoldingDTO, 0, len(order))
	for _, sym := range order {
		g := bySymbol[sym]
		var latestClose *decimal.Decimal
		priceRow, hasPrice := priceMap[sym]
		if hasPrice {
			c := priceRow.ClosePrice
			latestClose = &c
		}

		snap, err := ReplayWeightedAverageCost(g.events, latestClose)
		if err != nil {
			return nil, fmt.Errorf("replay %s: %w", sym, err)
		}
		if !includeClosed && !snap.HeldShares.IsPositive() {
			continue
		}
		res = append(res, buildHoldingDTO(sym, g.market, g.name, g.currency, g.sector, snap, priceRow, hasPrice))
	}
	return res, nil
}

func (s *Service) GetHoldingDetail(ctx context.Context, userID uuid.UUID, symbol string) (*HoldingDetailDTO, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	sec, err := s.q.GetStockSecurity(ctx, symbol)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) && !strings.Contains(symbol, ".") {
			for _, suffix := range []string{".TW", ".TWO"} {
				candidate := symbol + suffix
				if found, fErr := s.q.GetStockSecurity(ctx, candidate); fErr == nil {
					sec = found
					symbol = candidate
					err = nil
					break
				}
			}
		}
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrNotFound
			}
			return nil, fmt.Errorf("get security: %w", err)
		}
	}

	rows, err := s.q.ListStockTransactionsByUserAndSymbol(ctx, sqlc.ListStockTransactionsByUserAndSymbolParams{
		UserID: userID,
		Symbol: symbol,
	})
	if err != nil {
		return nil, fmt.Errorf("list symbol trades: %w", err)
	}

	priceMap, err := s.loadLatestPrices(ctx, []string{symbol})
	if err != nil {
		return nil, err
	}
	priceRow, hasPrice := priceMap[symbol]
	var latestClose *decimal.Decimal
	if hasPrice {
		c := priceRow.ClosePrice
		latestClose = &c
	}

	snap, err := ReplayWeightedAverageCost(rowsToTradeEvents(rows), latestClose)
	if err != nil {
		return nil, err
	}

	txs := make([]StockTxDTO, 0, len(rows))
	for _, r := range rows {
		txs = append(txs, toStockTxDTO(r))
	}

	return &HoldingDetailDTO{
		Holding:      buildHoldingDTO(sec.Symbol, sec.Market, sec.Name, strings.TrimSpace(sec.Currency), sec.Sector.String, snap, priceRow, hasPrice),
		Transactions: txs,
	}, nil
}

// --- Watchlist ---

func (s *Service) ListWatchlist(ctx context.Context, userID uuid.UUID) ([]WatchlistItemDTO, error) {
	rows, err := s.q.ListWatchlistByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list watchlist: %w", err)
	}
	symbols := make([]string, len(rows))
	for i, r := range rows {
		symbols[i] = r.Symbol
	}
	priceMap, err := s.loadLatestPrices(ctx, symbols)
	if err != nil {
		return nil, err
	}

	res := make([]WatchlistItemDTO, 0, len(rows))
	for _, r := range rows {
		item := WatchlistItemDTO{
			Symbol:   r.Symbol,
			Market:   r.Market,
			Name:     r.Name,
			Currency: strings.TrimSpace(r.Currency),
			Sector:   r.Sector.String,
		}
		if p, ok := priceMap[r.Symbol]; ok {
			lp := p.ClosePrice.StringFixed(4)
			item.LatestPrice = &lp
			if p.ChangePercent.Valid {
				cp := p.ChangePercent.Decimal.StringFixed(2)
				item.ChangePercent = &cp
			}
		}
		res = append(res, item)
	}
	return res, nil
}

func (s *Service) AddWatchlist(ctx context.Context, userID uuid.UUID, symbol, market, name, currency string) error {
	m, c, err := normalizeMarketAndCurrency(market, currency)
	if err != nil {
		return err
	}
	symbol = NormalizeSymbol(symbol, m)
	if symbol == "" {
		return fmt.Errorf("%w: symbol required", ErrInvalidInput)
	}
	if strings.TrimSpace(name) == "" {
		name = symbol
	}
	if _, err := s.q.UpsertStockSecurity(ctx, sqlc.UpsertStockSecurityParams{
		Symbol:   symbol,
		Market:   m,
		Name:     strings.TrimSpace(name),
		Currency: c,
	}); err != nil {
		return fmt.Errorf("upsert watchlist security: %w", err)
	}
	return s.q.AddToWatchlist(ctx, sqlc.AddToWatchlistParams{UserID: userID, Symbol: symbol})
}

func (s *Service) RemoveWatchlist(ctx context.Context, userID uuid.UUID, symbol string) error {
	affected, err := s.q.RemoveFromWatchlist(ctx, sqlc.RemoveFromWatchlistParams{
		UserID: userID,
		Symbol: strings.ToUpper(strings.TrimSpace(symbol)),
	})
	if err != nil {
		return fmt.Errorf("remove watchlist: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) loadLatestPrices(ctx context.Context, symbols []string) (map[string]sqlc.GetLatestStockPricesBySymbolsRow, error) {
	out := make(map[string]sqlc.GetLatestStockPricesBySymbolsRow, len(symbols))
	if len(symbols) == 0 {
		return out, nil
	}
	rows, err := s.q.GetLatestStockPricesBySymbols(ctx, symbols)
	if err != nil {
		return nil, fmt.Errorf("load latest prices: %w", err)
	}
	for _, r := range rows {
		out[r.Symbol] = r
	}
	return out, nil
}

func rowsToTradeEvents(rows []sqlc.StockTransaction) []TradeEvent {
	evs := make([]TradeEvent, len(rows))
	for i, r := range rows {
		evs[i] = TradeEvent{
			Action:      r.Action,
			Shares:      r.Shares,
			Price:       r.Price,
			Fee:         r.Fee,
			Tax:         r.Tax,
			TotalAmount: r.TotalAmount,
		}
	}
	return evs
}

func toStockTxDTO(r sqlc.StockTransaction) StockTxDTO {
	return StockTxDTO{
		ID:          r.ID,
		Symbol:      r.Symbol,
		Action:      r.Action,
		Shares:      r.Shares.StringFixed(6),
		Price:       r.Price.StringFixed(4),
		Fee:         r.Fee.StringFixed(4),
		Tax:         r.Tax.StringFixed(4),
		TotalAmount: r.TotalAmount.StringFixed(4),
		Currency:    strings.TrimSpace(r.Currency),
		TxDate:      r.TxDate.Time.Format("2006-01-02"),
		Note:        r.Note.String,
		CreatedAt:   r.CreatedAt.Time,
	}
}

func buildHoldingDTO(
	symbol, market, name, currency, sector string,
	snap *PositionSnapshot,
	priceRow sqlc.GetLatestStockPricesBySymbolsRow,
	hasPrice bool,
) HoldingDTO {
	dto := HoldingDTO{
		Symbol:         symbol,
		Market:         market,
		Name:           name,
		Currency:       currency,
		Sector:         sector,
		HeldShares:     snap.HeldShares.StringFixed(6),
		AvgCost:        snap.AvgCost.StringFixed(4),
		CostBasis:      snap.CostBasis.StringFixed(4),
		RealizedPnL:    snap.RealizedPnL.StringFixed(4),
		TotalDividends: snap.TotalDividends.StringFixed(4),
	}
	if hasPrice {
		lp := priceRow.ClosePrice.StringFixed(4)
		pd := priceRow.TradeDate.Time.Format("2006-01-02")
		dto.LatestPrice = &lp
		dto.PriceDate = &pd
		dto.IsStale = IsPriceStale(priceRow.TradeDate.Time, time.Now().UTC())
		if priceRow.ChangePercent.Valid {
			cp := priceRow.ChangePercent.Decimal.StringFixed(2)
			dto.ChangePercent = &cp
		}
	}
	if snap.MarketValue != nil {
		mv := snap.MarketValue.StringFixed(4)
		dto.MarketValue = &mv
	}
	if snap.UnrealizedPnL != nil {
		up := snap.UnrealizedPnL.StringFixed(4)
		dto.UnrealizedPnL = &up
	}
	if snap.ReturnPercent != nil {
		rp := snap.ReturnPercent.StringFixed(2)
		dto.ReturnPercent = &rp
	}
	return dto
}

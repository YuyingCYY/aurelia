-- ============================================================================
-- Stock Securities, Transactions, Prices & Watchlist
-- ============================================================================

-- name: UpsertStockSecurity :one
INSERT INTO stock_securities (symbol, market, name, currency, sector, is_active, updated_at)
VALUES ($1, $2, $3, $4, $5, TRUE, NOW())
ON CONFLICT (symbol)
DO UPDATE SET
    name = CASE WHEN EXCLUDED.name <> '' THEN EXCLUDED.name ELSE stock_securities.name END,
    sector = COALESCE(EXCLUDED.sector, stock_securities.sector),
    updated_at = NOW()
RETURNING symbol, market, name, currency, sector, is_active, updated_at;

-- name: GetStockSecurity :one
SELECT symbol, market, name, currency, sector, is_active, updated_at
FROM stock_securities
WHERE symbol = $1;

-- name: CreateStockTransaction :one
INSERT INTO stock_transactions (
    id, user_id, symbol, action, shares, price, fee, tax, total_amount, currency, tx_date, note
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, user_id, symbol, action, shares, price, fee, tax, total_amount, currency, tx_date, note, created_at;

-- name: ListStockTransactionsByUser :many
SELECT
    st.id, st.user_id, st.symbol, st.action, st.shares, st.price, st.fee, st.tax,
    st.total_amount, st.currency, st.tx_date, st.note, st.created_at,
    s.market, s.name AS security_name, s.sector
FROM stock_transactions st
JOIN stock_securities s ON s.symbol = st.symbol
WHERE st.user_id = $1
  AND ($2::text = '' OR s.market = $2)
ORDER BY st.tx_date ASC, st.created_at ASC;

-- name: ListStockTransactionsByUserAndSymbol :many
SELECT
    st.id, st.user_id, st.symbol, st.action, st.shares, st.price, st.fee, st.tax,
    st.total_amount, st.currency, st.tx_date, st.note, st.created_at
FROM stock_transactions st
WHERE st.user_id = $1 AND st.symbol = $2
ORDER BY st.tx_date ASC, st.created_at ASC;

-- name: GetStockTransactionByUserAndID :one
SELECT id, user_id, symbol, action, shares, price, fee, tax, total_amount, currency, tx_date, note, created_at
FROM stock_transactions
WHERE id = $1 AND user_id = $2;

-- name: DeleteStockTransactionByUserAndID :execrows
DELETE FROM stock_transactions
WHERE id = $1 AND user_id = $2;

-- name: GetLatestStockPricesBySymbols :many
SELECT DISTINCT ON (symbol)
    symbol, trade_date, close_price, prev_close, change_percent, source, fetched_at
FROM stock_daily_prices
WHERE symbol = ANY($1::text[])
ORDER BY symbol, trade_date DESC;

-- name: AddToWatchlist :exec
INSERT INTO stock_watchlist (user_id, symbol)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveFromWatchlist :execrows
DELETE FROM stock_watchlist
WHERE user_id = $1 AND symbol = $2;

-- name: ListWatchlistByUser :many
SELECT w.symbol, s.market, s.name, s.currency, s.sector, w.created_at
FROM stock_watchlist w
JOIN stock_securities s ON s.symbol = w.symbol
WHERE w.user_id = $1
ORDER BY w.created_at DESC;

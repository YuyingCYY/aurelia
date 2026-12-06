-- ============================================================================
-- Scheduler Active Symbols, Market Prices, FX Rates & Job Runs
-- ============================================================================

-- name: ListActiveSymbolsByMarket :many
SELECT DISTINCT s.symbol
FROM stock_securities s
WHERE s.market = $1
  AND (
      EXISTS (
          SELECT 1
          FROM stock_transactions st
          WHERE st.symbol = s.symbol
          GROUP BY st.user_id, st.symbol
          HAVING SUM(
              CASE
                  WHEN st.action IN ('BUY', 'STOCK_DIVIDEND') THEN st.shares
                  WHEN st.action = 'SELL' THEN -st.shares
                  ELSE 0
              END
          ) > 0
      )
      OR EXISTS (
          SELECT 1 FROM stock_watchlist sw WHERE sw.symbol = s.symbol
      )
  )
ORDER BY s.symbol ASC;

-- name: UpsertStockDailyPrice :exec
INSERT INTO stock_daily_prices (
    symbol, trade_date, open_price, high_price, low_price, close_price,
    prev_close, change_percent, volume, source, fetched_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())
ON CONFLICT (symbol, trade_date)
DO UPDATE SET
    open_price = EXCLUDED.open_price,
    high_price = EXCLUDED.high_price,
    low_price = EXCLUDED.low_price,
    close_price = EXCLUDED.close_price,
    prev_close = EXCLUDED.prev_close,
    change_percent = EXCLUDED.change_percent,
    volume = EXCLUDED.volume,
    source = EXCLUDED.source,
    fetched_at = NOW();

-- name: UpsertFXRate :exec
INSERT INTO fx_rates (base_currency, quote_currency, rate_date, rate)
VALUES ($1, $2, $3, $4)
ON CONFLICT (base_currency, quote_currency, rate_date)
DO UPDATE SET rate = EXCLUDED.rate;

-- name: GetLatestFXRate :one
SELECT base_currency, quote_currency, rate_date, rate
FROM fx_rates
WHERE base_currency = $1 AND quote_currency = $2
ORDER BY rate_date DESC
LIMIT 1;

-- name: CreateJobRun :one
INSERT INTO job_runs (id, job_name, status, processed_count, started_at)
VALUES ($1, $2, 'RUNNING', 0, NOW())
RETURNING id, job_name, status, processed_count, error_message, started_at, finished_at;

-- name: FinishJobRun :exec
UPDATE job_runs
SET status = $2,
    processed_count = $3,
    error_message = $4,
    finished_at = NOW()
WHERE id = $1;

-- name: ListRecentJobRuns :many
SELECT id, job_name, status, processed_count, error_message, started_at, finished_at
FROM job_runs
ORDER BY started_at DESC
LIMIT $1;

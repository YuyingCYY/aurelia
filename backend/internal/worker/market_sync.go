package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/notify"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
)

var ErrLockBusy = errors.New("job is already running on another worker")

type JobRunDTO struct {
	ID             uuid.UUID  `json:"id"`
	JobName        string     `json:"job_name"`
	Status         string     `json:"status"`
	ProcessedCount int32      `json:"processed_count"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	StartedAt      time.Time  `json:"started_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

type SyncResult struct {
	Status         string `json:"status"`
	ProcessedCount int    `json:"processed_count"`
}

type MarketSyncRunner struct {
	pool       *pgxpool.Pool
	q          *sqlc.Queries
	rdb        *redis.Client
	twProvider portfolio.MarketQuoteProvider
	usProvider portfolio.MarketQuoteProvider
	fxProvider portfolio.FXRateProvider
	alerter    notify.Enqueuer
}

func (r *MarketSyncRunner) SetAlerter(alerter notify.Enqueuer) {
	r.alerter = alerter
}

func NewMarketSyncRunner(
	pool *pgxpool.Pool,
	rdb *redis.Client,
	twProvider portfolio.MarketQuoteProvider,
	usProvider portfolio.MarketQuoteProvider,
	fxProvider portfolio.FXRateProvider,
) *MarketSyncRunner {
	return &MarketSyncRunner{
		pool:       pool,
		q:          sqlc.New(pool),
		rdb:        rdb,
		twProvider: twProvider,
		usProvider: usProvider,
		fxProvider: fxProvider,
	}
}

// SyncMarketPrices fetches daily closing quotes for active symbols in the given market (TW or US).
// Used by scheduled cron runs: skips unchanged trade dates and records SKIPPED_HOLIDAY.
func (r *MarketSyncRunner) SyncMarketPrices(ctx context.Context, market string) (*SyncResult, error) {
	return r.SyncMarketPricesWithOptions(ctx, market, false)
}

// SyncMarketPricesWithOptions fetches quotes for active symbols in the given market (TW or US).
// When forceRefresh is true (manual trigger), quotes are always upserted even if trade_date matches
// the latest stored date so intraday/manual refreshes always pull the latest price.
func (r *MarketSyncRunner) SyncMarketPricesWithOptions(ctx context.Context, market string, forceRefresh bool) (*SyncResult, error) {
	market = strings.ToUpper(strings.TrimSpace(market))
	jobName := "sync_tw_stock_prices"
	provider := r.twProvider
	if market == "US" {
		jobName = "sync_us_stock_prices"
		provider = r.usProvider
	}

	lock, acquired, err := AcquireLock(ctx, r.rdb, jobName, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrLockBusy
	}
	defer lock.Release(ctx)

	run, err := r.q.CreateJobRun(ctx, sqlc.CreateJobRunParams{
		ID:      uuid.New(),
		JobName: jobName,
	})
	if err != nil {
		return nil, fmt.Errorf("create job run: %w", err)
	}

	symbols, err := r.q.ListActiveSymbolsByMarket(ctx, market)
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
		return nil, fmt.Errorf("list active symbols: %w", err)
	}
	if len(symbols) == 0 {
		r.finishRun(ctx, run.ID, "SUCCESS", 0, "")
		return &SyncResult{Status: "SUCCESS", ProcessedCount: 0}, nil
	}

	// Load existing latest trade dates to detect market holidays (SKIPPED_HOLIDAY)
	existingRows, err := r.q.GetLatestStockPricesBySymbols(ctx, symbols)
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
		return nil, fmt.Errorf("load existing latest prices: %w", err)
	}
	latestDates := make(map[string]time.Time, len(existingRows))
	for _, row := range existingRows {
		latestDates[row.Symbol] = row.TradeDate.Time
	}

	quotes, err := provider.FetchQuotes(ctx, symbols)
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
		return nil, fmt.Errorf("fetch %s quotes: %w", market, err)
	}
	if len(quotes) == 0 {
		r.finishRun(ctx, run.ID, "SKIPPED_HOLIDAY", 0, "")
		return &SyncResult{Status: "SKIPPED_HOLIDAY", ProcessedCount: 0}, nil
	}

	written := 0
	for _, q := range quotes {
		if !forceRefresh {
			if existingDate, hasExisting := latestDates[q.Symbol]; hasExisting {
				if !q.TradeDate.After(existingDate) {
					// Scheduled run: quote date is not newer than what we already have -> market holiday
					continue
				}
			}
		}

		err := r.q.UpsertStockDailyPrice(ctx, sqlc.UpsertStockDailyPriceParams{
			Symbol:        q.Symbol,
			TradeDate:     pgtype.Date{Time: q.TradeDate, Valid: true},
			OpenPrice:     decimal.NullDecimal{Decimal: q.Open, Valid: true},
			HighPrice:     decimal.NullDecimal{Decimal: q.High, Valid: true},
			LowPrice:      decimal.NullDecimal{Decimal: q.Low, Valid: true},
			ClosePrice:    q.Close,
			PrevClose:     decimal.NullDecimal{Decimal: q.PrevClose, Valid: true},
			ChangePercent: decimal.NullDecimal{Decimal: q.ChangePercent, Valid: true},
			Volume:        pgtype.Int8{Int64: q.Volume, Valid: q.Volume > 0},
			Source:        pgtype.Text{String: q.Source, Valid: true},
		})
		if err != nil {
			r.finishRun(ctx, run.ID, "FAILED", written, err.Error())
			return nil, fmt.Errorf("upsert price %s: %w", q.Symbol, err)
		}
		written++

		if r.rdb != nil {
			cached, _ := json.Marshal(map[string]string{
				"close":      q.Close.StringFixed(4),
				"trade_date": q.TradeDate.Format("2006-01-02"),
				"source":     q.Source,
			})
			_ = r.rdb.Set(ctx, "quote:"+q.Symbol, cached, 24*time.Hour).Err()
		}
	}

	status := "SUCCESS"
	if written == 0 {
		status = "SKIPPED_HOLIDAY"
	}
	r.finishRun(ctx, run.ID, status, written, "")
	return &SyncResult{Status: status, ProcessedCount: written}, nil
}

// SyncFXRates fetches daily currency exchange rates and upserts them into fx_rates.
func (r *MarketSyncRunner) SyncFXRates(ctx context.Context) (*SyncResult, error) {
	const jobName = "sync_fx_rates"
	lock, acquired, err := AcquireLock(ctx, r.rdb, jobName, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrLockBusy
	}
	defer lock.Release(ctx)

	run, err := r.q.CreateJobRun(ctx, sqlc.CreateJobRunParams{
		ID:      uuid.New(),
		JobName: jobName,
	})
	if err != nil {
		return nil, fmt.Errorf("create fx job run: %w", err)
	}

	rates, err := r.fxProvider.FetchRates(ctx)
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
		return nil, fmt.Errorf("fetch fx rates: %w", err)
	}

	for _, fx := range rates {
		if err := r.q.UpsertFXRate(ctx, sqlc.UpsertFXRateParams{
			BaseCurrency:  fx.BaseCurrency,
			QuoteCurrency: fx.QuoteCurrency,
			RateDate:      pgtype.Date{Time: fx.RateDate, Valid: true},
			Rate:          fx.Rate,
		}); err != nil {
			r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
			return nil, fmt.Errorf("upsert fx %s/%s: %w", fx.BaseCurrency, fx.QuoteCurrency, err)
		}
	}

	r.finishRun(ctx, run.ID, "SUCCESS", len(rates), "")
	return &SyncResult{Status: "SUCCESS", ProcessedCount: len(rates)}, nil
}

func (r *MarketSyncRunner) ListRecentJobRuns(ctx context.Context, limit int32) ([]JobRunDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.q.ListRecentJobRuns(ctx, limit)
	if err != nil {
		return nil, err
	}
	res := make([]JobRunDTO, 0, len(rows))
	for _, row := range rows {
		dto := JobRunDTO{
			ID:             row.ID,
			JobName:        row.JobName,
			Status:         row.Status,
			ProcessedCount: row.ProcessedCount,
			ErrorMessage:   row.ErrorMessage.String,
			StartedAt:      row.StartedAt.Time,
		}
		if row.FinishedAt.Valid {
			t := row.FinishedAt.Time
			dto.FinishedAt = &t
		}
		res = append(res, dto)
	}
	return res, nil
}

func (r *MarketSyncRunner) finishRun(ctx context.Context, id uuid.UUID, status string, count int, errMsg string) {
	_ = r.q.FinishJobRun(ctx, sqlc.FinishJobRunParams{
		ID:             id,
		Status:         status,
		ProcessedCount: int32(count),
		ErrorMessage:   pgtype.Text{String: errMsg, Valid: errMsg != ""},
	})
}

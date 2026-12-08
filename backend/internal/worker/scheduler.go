package worker

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/notify"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

const (
	TaskSyncTWStockPrices      = "market:sync_tw_stock_prices"
	TaskSyncUSStockPrices      = "market:sync_us_stock_prices"
	TaskSyncFXRates            = "market:sync_fx_rates"
	TaskGenerateRecurringTx    = "cashflow:generate_recurring_tx"
	TaskGenerateMonthlyIncomes = "cashflow:generate_monthly_incomes"
	TaskSnapshotDailyNetWorth  = "wealth:snapshot_daily_net_worth"
)

// ExponentialRetryDelay implements 1m -> 5m -> 15m backoff per docs/05.
func ExponentialRetryDelay(n int, _ error, _ *asynq.Task) time.Duration {
	switch n {
	case 0:
		return 1 * time.Minute
	case 1:
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// Engine manages both the Asynq task worker and cron schedulers.
type Engine struct {
	server      *asynq.Server
	twScheduler *asynq.Scheduler
	usScheduler *asynq.Scheduler
	runner      *MarketSyncRunner
	notifySvc   *notify.Service
	log         *slog.Logger
}

func (e *Engine) SetNotifyService(svc *notify.Service) {
	e.notifySvc = svc
}

func NewEngine(redisURL string, runner *MarketSyncRunner, log *slog.Logger) (*Engine, error) {
	redisOpt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, err
	}

	srv := asynq.NewServer(redisOpt, asynq.Config{
		Concurrency:    2,
		RetryDelayFunc: ExponentialRetryDelay,
	})

	taipeiLoc, _ := time.LoadLocation("Asia/Taipei")
	if taipeiLoc == nil {
		taipeiLoc = time.FixedZone("CST", 8*3600)
	}
	nyLoc, _ := time.LoadLocation("America/New_York")
	if nyLoc == nil {
		nyLoc = time.UTC
	}

	twSched := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{Location: taipeiLoc})
	usSched := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{Location: nyLoc})

	// Cron schedules aligned with docs/05-automation-and-scheduler.md
	_, _ = twSched.Register("5 0 * * *", asynq.NewTask(TaskGenerateRecurringTx, nil), asynq.MaxRetry(3))
	_, _ = twSched.Register("10 0 1 * *", asynq.NewTask(TaskGenerateMonthlyIncomes, nil), asynq.MaxRetry(3))
	_, _ = twSched.Register("0 8 * * *", asynq.NewTask(TaskSnapshotDailyNetWorth, nil), asynq.MaxRetry(3))
	_, _ = twSched.Register("30 14 * * 1-5", asynq.NewTask(TaskSyncTWStockPrices, nil), asynq.MaxRetry(3))
	_, _ = twSched.Register("0 16 * * 1-5", asynq.NewTask(TaskSyncFXRates, nil), asynq.MaxRetry(3))
	_, _ = usSched.Register("30 17 * * 1-5", asynq.NewTask(TaskSyncUSStockPrices, nil), asynq.MaxRetry(3))

	return &Engine{
		server:      srv,
		twScheduler: twSched,
		usScheduler: usSched,
		runner:      runner,
		log:         log,
	}, nil
}

func (e *Engine) Start() {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskSyncTWStockPrices, func(ctx context.Context, _ *asynq.Task) error {
		_, err := e.runner.SyncMarketPrices(ctx, "TW")
		if errors.Is(err, ErrLockBusy) {
			return nil
		}
		return err
	})
	mux.HandleFunc(TaskSyncUSStockPrices, func(ctx context.Context, _ *asynq.Task) error {
		_, err := e.runner.SyncMarketPrices(ctx, "US")
		if errors.Is(err, ErrLockBusy) {
			return nil
		}
		return err
	})
	mux.HandleFunc(TaskSyncFXRates, func(ctx context.Context, _ *asynq.Task) error {
		_, err := e.runner.SyncFXRates(ctx)
		if errors.Is(err, ErrLockBusy) {
			return nil
		}
		return err
	})
	mux.HandleFunc(TaskGenerateRecurringTx, func(ctx context.Context, _ *asynq.Task) error {
		_, err := e.runner.GenerateRecurringTransactions(ctx, time.Time{})
		if errors.Is(err, ErrLockBusy) {
			return nil
		}
		return err
	})
	mux.HandleFunc(TaskGenerateMonthlyIncomes, func(ctx context.Context, _ *asynq.Task) error {
		_, err := e.runner.GenerateMonthlyIncomes(ctx, time.Time{})
		if errors.Is(err, ErrLockBusy) {
			return nil
		}
		return err
	})
	mux.HandleFunc(TaskSnapshotDailyNetWorth, func(ctx context.Context, _ *asynq.Task) error {
		_, err := e.runner.SnapshotDailyNetWorth(ctx, time.Time{})
		if errors.Is(err, ErrLockBusy) {
			return nil
		}
		return err
	})
	mux.HandleFunc(notify.TaskTypeSendNotification, notify.HandleAlertTask(e.notifySvc))

	go func() {
		if err := e.server.Run(mux); err != nil {
			e.log.Error("asynq worker stopped", slog.Any("error", err))
		}
	}()
	go func() {
		if err := e.twScheduler.Run(); err != nil {
			e.log.Error("taipei scheduler stopped", slog.Any("error", err))
		}
	}()
	go func() {
		if err := e.usScheduler.Run(); err != nil {
			e.log.Error("new york scheduler stopped", slog.Any("error", err))
		}
	}()
}

func (e *Engine) Shutdown() {
	e.twScheduler.Shutdown()
	e.usScheduler.Shutdown()
	e.server.Shutdown()
}

// RegisterSystemRoutes exposes /api/v1/system/jobs for observing & manually triggering sync jobs.
func RegisterSystemRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc, runner *MarketSyncRunner) {
	sys := v1.Group("/system", authMW)
	sys.GET("/jobs", func(c *gin.Context) {
		runs, err := runner.ListRecentJobRuns(c.Request.Context(), 20)
		if err != nil {
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list job runs")
			return
		}
		httpx.OK(c, runs)
	})
	sys.POST("/jobs/:name/trigger", func(c *gin.Context) {
		var (
			res *SyncResult
			err error
		)
		switch c.Param("name") {
		case "sync_tw_stock_prices":
			res, err = runner.SyncMarketPricesWithOptions(c.Request.Context(), "TW", true)
		case "sync_us_stock_prices":
			res, err = runner.SyncMarketPricesWithOptions(c.Request.Context(), "US", true)
		case "sync_fx_rates":
			res, err = runner.SyncFXRates(c.Request.Context())
		case "generate_recurring_tx":
			res, err = runner.GenerateRecurringTransactions(c.Request.Context(), time.Time{})
		case "generate_monthly_incomes":
			res, err = runner.GenerateMonthlyIncomes(c.Request.Context(), time.Time{})
		case "snapshot_daily_net_worth":
			res, err = runner.SnapshotDailyNetWorth(c.Request.Context(), time.Time{})
		default:
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "unknown job name")
			return
		}
		if err != nil {
			if errors.Is(err, ErrLockBusy) {
				httpx.Fail(c, http.StatusConflict, httpx.CodeConflict, err.Error())
				return
			}
			httpx.Fail(c, http.StatusBadGateway, httpx.CodeServiceUnavail, err.Error())
			return
		}
		httpx.OK(c, res)
	})
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/YuyingCYY/aurelia/backend/internal/config"
	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/notify"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/transfer"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/trips"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/logger"
	"github.com/YuyingCYY/aurelia/backend/internal/worker"
)

func buildRouter(cfg *config.Config, log *slog.Logger, pool *pgxpool.Pool, redisClient *redis.Client, cipher *crypto.Cipher, syncRunner *worker.MarketSyncRunner, notifySvc *notify.Service) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery(), middleware.RequestLogger(log))

	v1 := router.Group("/api/v1")
	v1.GET("/health", func(c *gin.Context) {
		checkCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		dbOK := pool.Ping(checkCtx) == nil
		redisOK := redisClient.Ping(checkCtx).Err() == nil

		status := gin.H{
			"status": "ok",
			"checks": gin.H{
				"postgres": dbOK,
				"redis":    redisOK,
			},
		}
		if !dbOK || !redisOK {
			status["status"] = "degraded"
			httpx.Fail(c, http.StatusServiceUnavailable, httpx.CodeServiceUnavail, "dependency check failed", status)
			return
		}
		httpx.OK(c, status)
	})

	tokenMgr := auth.NewTokenManager(cfg.JWTSecret)
	authSvc := auth.NewService(pool, tokenMgr, cipher)
	ledgerMetaSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(ledgerMetaSvc.SeedDefaultsForUser)

	authHandler := auth.NewHandler(authSvc, cfg.CookieSecure)
	authHandler.RegisterRoutes(v1, redisClient)

	authMW := middleware.RequireAuth(authSvc)
	ledger.NewMetaHandler(ledgerMetaSvc).RegisterRoutes(v1, authMW)
	ledger.NewTxHandler(ledger.NewTxService(pool)).RegisterRoutes(v1, authMW)
	analyticsSvc := ledger.NewAnalyticsService(pool)
	ledger.NewAnalyticsHandler(analyticsSvc).RegisterRoutes(v1, authMW)
	cashflowSvc := cashflow.NewService(pool)
	cashflow.NewHandler(cashflowSvc).RegisterRoutes(v1, authMW)
	portfolioSvc := portfolio.NewService(pool)
	portfolio.NewHandler(portfolioSvc).RegisterRoutes(v1, authMW)
	wealthSvc := wealth.NewService(pool, ledgerMetaSvc, portfolioSvc)
	wealth.NewHandler(wealthSvc).RegisterRoutes(v1, authMW)
	aiSettingsSvc := ai.NewSettingsService(pool, cipher, nil)
	ai.NewSettingsHandler(aiSettingsSvc).RegisterRoutes(v1, authMW)
	aiRegistry := ai.NewToolRegistry()
	ai.RegisterCoreSkills(aiRegistry, analyticsSvc, cashflowSvc, portfolioSvc, wealthSvc)
	tripsSvc := trips.NewService(pool)
	ai.RegisterTripSkills(aiRegistry, tripsSvc)
	aiOrch := ai.NewOrchestrator(pool, aiSettingsSvc, ai.NewGeminiStreamProvider(), aiRegistry)
	ai.NewChatHandler(aiOrch, redisClient).RegisterRoutes(v1, authMW)
	ai.NewReceiptHandler(ai.NewReceiptService(pool, aiSettingsSvc, nil), redisClient).RegisterRoutes(v1, authMW)
	transfer.NewHandler(transfer.NewService(pool)).RegisterRoutes(v1, authMW)
	trips.NewHandler(tripsSvc).RegisterRoutes(v1, authMW)
	if notifySvc != nil {
		notify.NewHandler(notifySvc).RegisterRoutes(v1, authMW)
	}
	if syncRunner != nil {
		worker.RegisterSystemRoutes(v1, authMW, syncRunner)
	}

	return router
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", slog.Any("error", err))
		os.Exit(1)
	}

	log := logger.New(cfg.AppEnv)
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	cipher, err := crypto.NewAESGCM(cfg.MasterEncryptionKey)
	if err != nil {
		log.Error("failed to init aes-gcm cipher", slog.Any("error", err))
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pool.Close()

	redisClient, err := cache.NewRedis(ctx, cfg.RedisURL)
	if err != nil {
		log.Error("failed to connect redis", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() { _ = redisClient.Close() }()

	yahooProvider := portfolio.NewYahooChartProvider()
	usProvider := &portfolio.FallbackMarketProvider{
		Primary:   portfolio.NewFinnhubProvider(cfg.FinnhubAPIKey),
		Secondary: yahooProvider,
	}
	syncRunner := worker.NewMarketSyncRunner(pool, redisClient, yahooProvider, usProvider, portfolio.NewOpenERFXProvider())
	notifySvc := notify.NewService(pool, cipher, nil)
	if enqueuer, err := notify.NewAsynqEnqueuer(cfg.RedisURL); err == nil {
		syncRunner.SetAlerter(enqueuer)
		defer func() { _ = enqueuer.Close() }()
	}
	workerEngine, err := worker.NewEngine(cfg.RedisURL, syncRunner, log)
	if err != nil {
		log.Error("failed to init asynq worker engine", slog.Any("error", err))
		os.Exit(1)
	}
	workerEngine.SetNotifyService(notifySvc)
	workerEngine.Start()
	defer workerEngine.Shutdown()

	router := buildRouter(cfg, log, pool, redisClient, cipher, syncRunner, notifySvc)

	srv := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("aurelia backend starting", slog.String("addr", srv.Addr), slog.String("env", cfg.AppEnv))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server error", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("server forced to shutdown", slog.Any("error", err))
	}
}

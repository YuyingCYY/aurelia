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

	"github.com/YuyingCYY/aurelia/backend/internal/config"
	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/logger"
)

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

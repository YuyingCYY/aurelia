//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/config"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestHTTPFullChainIntegration_EnvelopeAuthCookiesAndStatusCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable"
	}
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	rdb, err := cache.NewRedis(ctx, redisURL)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	cipher, err := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("init cipher: %v", err)
	}
	cfg := &config.Config{
		AppEnv:       "test",
		JWTSecret:    "test-jwt-secret-32-chars-minimum!!",
		CookieSecure: false,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := buildRouter(cfg, log, pool, rdb, cipher, nil, nil)

	// 1. Health endpoint -> 200 OK with unified envelope {data: {status: "ok"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 2. Protected route without token -> 401 UNAUTHORIZED with unified error envelope
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /accounts = %d, want 401", rec.Code)
	}
	var errEnv struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errEnv); err != nil || errEnv.Error == nil || errEnv.Error.Code != "UNAUTHORIZED" {
		t.Fatalf("unexpected 401 envelope: %s", rec.Body.String())
	}

	// 3. Register via HTTP -> 201 Created, access_token in data, HttpOnly + SameSite=Strict refresh cookie
	email := fmt.Sprintf("httpchain-%s@aurelia.test", uuid.NewString()[:8])
	regBody, _ := json.Marshal(map[string]string{
		"email":         email,
		"password":      "Str0ngP@ssword!",
		"display_name":  "HTTPChainUser",
		"base_currency": "TWD",
		"timezone":      "Asia/Taipei",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /auth/register = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	setCookie := strings.Join(rec.Header().Values("Set-Cookie"), "; ")
	if !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Strict") {
		t.Fatalf("expected HttpOnly and SameSite=Strict on refresh cookie, got: %q", setCookie)
	}

	var regEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &regEnv); err != nil || regEnv.Data.AccessToken == "" {
		t.Fatalf("missing access_token in register envelope: %s", rec.Body.String())
	}

	// 4. Authenticated GET /api/v1/accounts -> 200 OK with seeded default accounts
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+regEnv.Data.AccessToken)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /accounts = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var accEnv struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &accEnv); err != nil || len(accEnv.Data) == 0 {
		t.Fatalf("expected seeded accounts in data envelope, got: %s", rec.Body.String())
	}

	// 5. Non-existent transaction -> 404 NOT_FOUND with unified error envelope
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/transactions/"+uuid.NewString(), nil)
	req.Header.Set("Authorization", "Bearer "+regEnv.Data.AccessToken)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET unknown transaction = %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

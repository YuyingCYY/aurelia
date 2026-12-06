//go:build integration

package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func setupTestRouter(t *testing.T) (*gin.Engine, func()) {
	t.Helper()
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
	rdb, err := cache.NewRedis(ctx, redisURL)
	if err != nil {
		pool.Close()
		t.Fatalf("connect redis: %v", err)
	}
	_ = rdb.FlushDB(ctx).Err()

	cipher, err := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("init cipher: %v", err)
	}

	tokenMgr := auth.NewTokenManager("integration-test-jwt-secret-32-bytes!!")
	svc := auth.NewService(pool, tokenMgr, cipher)
	handler := auth.NewHandler(svc, false)

	r := gin.New()
	v1 := r.Group("/api/v1")
	handler.RegisterRoutes(v1, rdb)

	cleanup := func() {
		_ = rdb.Close()
		pool.Close()
	}
	return r, cleanup
}

func doJSON(t *testing.T, r http.Handler, method, path string, body any, bearer string, cookie *http.Cookie, remoteIP string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if remoteIP != "" {
		req.RemoteAddr = remoteIP + ":12345"
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func findRefreshCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.RefreshCookieName {
			return c
		}
	}
	return nil
}

func TestAuthIntegration_FullLifecycleReuseIDOR2FAAndRateLimit(t *testing.T) {
	r, cleanup := setupTestRouter(t)
	defer cleanup()

	emailA := fmt.Sprintf("alice-%s@aurelia.test", uuid.NewString()[:8])
	emailB := fmt.Sprintf("bob-%s@aurelia.test", uuid.NewString()[:8])

	// 1. Register User A
	w := doJSON(t, r, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        emailA,
		"password":     "Str0ngP@ssword!",
		"display_name": "Alice",
	}, "", nil, "10.0.0.1")
	if w.Code != http.StatusCreated {
		t.Fatalf("register A status=%d body=%s", w.Code, w.Body.String())
	}
	cookie1 := findRefreshCookie(w)
	if cookie1 == nil || !cookie1.HttpOnly || cookie1.SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected HttpOnly SameSite=Strict refresh cookie, got %+v", cookie1)
	}

	var regEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &regEnv)
	accessA := regEnv.Data.AccessToken

	// 2. Refresh Rotation: cookie1 -> cookie2
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/refresh", nil, "", cookie1, "10.0.0.1")
	if w.Code != http.StatusOK {
		t.Fatalf("refresh 1 status=%d body=%s", w.Code, w.Body.String())
	}
	cookie2 := findRefreshCookie(w)
	if cookie2 == nil || cookie2.Value == cookie1.Value {
		t.Fatalf("expected rotated refresh cookie")
	}

	// 3. Reuse Detection: replaying revoked cookie1 MUST return 401 AND revoke cookie2's entire family!
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/refresh", nil, "", cookie1, "10.0.0.1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh token reuse, got %d", w.Code)
	}
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/refresh", nil, "", cookie2, "10.0.0.1")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected entire family to be revoked after reuse attack, got %d", w.Code)
	}

	// 4. Fresh login for User A + Register User B -> IDOR session revocation check
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    emailA,
		"password": "Str0ngP@ssword!",
	}, "", nil, "10.0.0.2")
	if w.Code != http.StatusOK {
		t.Fatalf("login A status=%d", w.Code)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &regEnv)
	accessA = regEnv.Data.AccessToken

	w = doJSON(t, r, http.MethodGet, "/api/v1/auth/sessions", nil, accessA, nil, "10.0.0.2")
	var sessEnv struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &sessEnv)
	if len(sessEnv.Data) == 0 {
		t.Fatal("expected active session for User A")
	}
	sessionAID := sessEnv.Data[0].ID

	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        emailB,
		"password":     "Str0ngP@ssword!",
		"display_name": "Bob",
	}, "", nil, "10.0.0.3")
	_ = json.Unmarshal(w.Body.Bytes(), &regEnv)
	accessB := regEnv.Data.AccessToken

	// IDOR: User B tries to revoke User A's session -> MUST return 404
	w = doJSON(t, r, http.MethodDelete, "/api/v1/auth/sessions/"+sessionAID, nil, accessB, nil, "10.0.0.3")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user session revoke (IDOR), got %d", w.Code)
	}

	// 5. 2FA Setup -> Verify -> Login with TOTP -> Login with one-time Recovery Code
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/2fa/setup", nil, accessA, nil, "10.0.0.2")
	if w.Code != http.StatusOK {
		t.Fatalf("2fa setup status=%d body=%s", w.Code, w.Body.String())
	}
	var setupEnv struct {
		Data struct {
			Secret string `json:"secret"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &setupEnv)
	totpCode, _ := totp.GenerateCode(setupEnv.Data.Secret, time.Now())

	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/2fa/verify", map[string]any{"code": totpCode}, accessA, nil, "10.0.0.2")
	if w.Code != http.StatusOK {
		t.Fatalf("2fa verify status=%d body=%s", w.Code, w.Body.String())
	}
	var verifyEnv struct {
		Data struct {
			RecoveryCodes []string `json:"recovery_codes"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &verifyEnv)
	if len(verifyEnv.Data.RecoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %d", len(verifyEnv.Data.RecoveryCodes))
	}

	// Login now requires 2FA
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    emailA,
		"password": "Str0ngP@ssword!",
	}, "", nil, "10.0.0.4")
	var challengeEnv struct {
		Data struct {
			Requires2FA    bool   `json:"requires_2fa"`
			ChallengeToken string `json:"challenge_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &challengeEnv)
	if !challengeEnv.Data.Requires2FA || challengeEnv.Data.ChallengeToken == "" {
		t.Fatalf("expected requires_2fa=true with challenge_token, got %s", w.Body.String())
	}

	// Complete login using one-time recovery code
	recoveryCode := verifyEnv.Data.RecoveryCodes[0]
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/login/2fa", map[string]any{
		"challenge_token": challengeEnv.Data.ChallengeToken,
		"code":            recoveryCode,
	}, "", nil, "10.0.0.4")
	if w.Code != http.StatusOK {
		t.Fatalf("2fa login with recovery code status=%d body=%s", w.Code, w.Body.String())
	}

	// Reusing the SAME recovery code MUST fail with 401
	w = doJSON(t, r, http.MethodPost, "/api/v1/auth/login/2fa", map[string]any{
		"challenge_token": challengeEnv.Data.ChallengeToken,
		"code":            recoveryCode,
	}, "", nil, "10.0.0.4")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when reusing consumed recovery code, got %d", w.Code)
	}

	// 6. Rate Limiting: 11th request from same IP MUST return 429
	var lastStatus int
	for i := 0; i < 11; i++ {
		w = doJSON(t, r, http.MethodPost, "/api/v1/auth/login", map[string]any{
			"email":    emailA,
			"password": "WrongPassword!",
		}, "", nil, "10.9.9.9")
		lastStatus = w.Code
	}
	if lastStatus != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests on 11th attempt, got %d", lastStatus)
	}
}

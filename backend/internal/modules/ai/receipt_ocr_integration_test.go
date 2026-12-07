//go:build integration

package ai_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

type stubReceiptParser struct {
	result *ai.ReceiptParseResult
	err    error
}

func (s *stubReceiptParser) ParseReceipt(_ context.Context, _, _, _ string, _ []byte, _ []string) (*ai.ReceiptParseResult, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.result, nil
}

func buildMultipartReceiptReq(t *testing.T, url, token, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func TestReceiptOCRIntegration_ValidationBYOKCategoryMatchAndNoDiskSpill(t *testing.T) {
	gin.SetMode(gin.TestMode)

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	cipher, _ := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	tokenMgr := auth.NewTokenManager("test-secret-32-chars-minimum-len!!")
	authSvc := auth.NewService(pool, tokenMgr, cipher)
	ledgerMeta := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(ledgerMeta.SeedDefaultsForUser)

	reg, err := authSvc.Register(ctx, fmt.Sprintf("ocr-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "OCRUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	accessToken := reg.AccessToken

	settingsSvc := ai.NewSettingsService(pool, cipher, nil)
	parser := &stubReceiptParser{
		result: &ai.ReceiptParseResult{
			IsReceipt:         true,
			Confidence:        "HIGH",
			Merchant:          "星巴克",
			Amount:            "165",
			Currency:          "TWD",
			TxDate:            "2026-12-07",
			SuggestedCategory: "餐飲",
			Note:              "星巴克大杯那堤",
			Items:             []string{"大杯那堤"},
		},
	}
	receiptSvc := ai.NewReceiptService(pool, settingsSvc, parser)
	receiptHandler := ai.NewReceiptHandler(receiptSvc, nil)

	router := gin.New()
	v1 := router.Group("/api/v1")
	receiptHandler.RegisterRoutes(v1, middleware.RequireAuth(authSvc))

	validPNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52}

	// 1. Unconfigured Gemini BYOK key -> 400 AI_KEY_NOT_CONFIGURED
	w := httptest.NewRecorder()
	router.ServeHTTP(w, buildMultipartReceiptReq(t, "/api/v1/ai/receipt-parse", accessToken, "receipt.png", validPNG))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unconfigured key, got %d body=%s", w.Code, w.Body.String())
	}
	if !bytes.Contains(w.Body.Bytes(), []byte("AI_KEY_NOT_CONFIGURED")) {
		t.Fatalf("expected AI_KEY_NOT_CONFIGURED error code, got %s", w.Body.String())
	}

	// Configure user's BYOK key
	rawKey := "AIzaSyAureliaOCRIntegrationKey99"
	if _, err := settingsSvc.UpdateSettings(ctx, reg.User.ID, &rawKey, ai.ModelGemini25Flash); err != nil {
		t.Fatalf("save key: %v", err)
	}

	// 2. Invalid MIME disguised as .jpg -> 400 RECEIPT_INVALID_MIME
	w = httptest.NewRecorder()
	router.ServeHTTP(w, buildMultipartReceiptReq(t, "/api/v1/ai/receipt-parse", accessToken, "fake.jpg", []byte("hello world not jpeg")))
	if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte("RECEIPT_INVALID_MIME")) {
		t.Fatalf("expected 400 RECEIPT_INVALID_MIME, got %d %s", w.Code, w.Body.String())
	}

	// 3. Oversized file (>5MB) -> 400 RECEIPT_FILE_TOO_LARGE
	oversized := make([]byte, ai.MaxReceiptImageBytes+1024)
	copy(oversized, validPNG)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, buildMultipartReceiptReq(t, "/api/v1/ai/receipt-parse", accessToken, "huge.png", oversized))
	if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte("RECEIPT_FILE_TOO_LARGE")) {
		t.Fatalf("expected 400 RECEIPT_FILE_TOO_LARGE, got %d %s", w.Code, w.Body.String())
	}

	// 4. Valid PNG receipt -> 200 OK, matches user's seeded expense category, and spills zero files to TMPDIR
	isolatedTmp := t.TempDir()
	t.Setenv("TMPDIR", isolatedTmp)

	w = httptest.NewRecorder()
	router.ServeHTTP(w, buildMultipartReceiptReq(t, "/api/v1/ai/receipt-parse", accessToken, "starbucks.png", validPNG))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", w.Code, w.Body.String())
	}

	entries, err := os.ReadDir(isolatedTmp)
	if err != nil {
		t.Fatalf("read isolated tmpdir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero files written to disk, found %d entries", len(entries))
	}

	var env struct {
		Data ai.ReceiptParseResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !env.Data.IsReceipt || env.Data.Amount != "165" || env.Data.SuggestedCategoryID == nil || *env.Data.SuggestedCategoryID == "" {
		t.Fatalf("expected parsed receipt with matched category id, got %+v", env.Data)
	}

	// 5. Blurry / non-receipt photo -> 200 OK degraded result with empty amount and warning
	parser.result = &ai.ReceiptParseResult{
		IsReceipt:  false,
		Confidence: "LOW",
		Amount:     "500",
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, buildMultipartReceiptReq(t, "/api/v1/ai/receipt-parse", accessToken, "blurry.png", validPNG))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for non-receipt degradation, got %d body=%s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode degraded response: %v", err)
	}
	if env.Data.IsReceipt || env.Data.Amount != "" || env.Data.Warning == "" {
		t.Fatalf("expected degraded non-receipt with empty amount and warning, got %+v", env.Data)
	}
}

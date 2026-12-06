//go:build integration

package ai_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

type stubTester struct {
	validKey string
}

func (s *stubTester) TestKey(_ context.Context, apiKey, _ string) error {
	if apiKey != s.validKey {
		return ai.ErrGeminiAuthFailed
	}
	return nil
}

func TestAISettingsIntegration_EncryptMaskTestAndDelete(t *testing.T) {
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
	authSvc := auth.NewService(pool, auth.NewTokenManager("test-secret-32-chars-minimum-len!!"), cipher)
	reg, err := authSvc.Register(ctx, fmt.Sprintf("ai-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "AITestUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID

	const rawKey = "AIzaSyAureliaBYOKSecretKey9xQk"
	aiSvc := ai.NewSettingsService(pool, cipher, &stubTester{validKey: rawKey})

	// 1. Initially unconfigured -> TestConnection returns ErrAPIKeyNotConfigured
	initial, err := aiSvc.GetSettings(ctx, userID)
	if err != nil || initial.HasAPIKey || initial.MaskedAPIKey != "" {
		t.Fatalf("unexpected initial settings: %+v err=%v", initial, err)
	}
	if _, err := aiSvc.TestConnection(ctx, userID, "", ""); !errors.Is(err, ai.ErrAPIKeyNotConfigured) {
		t.Fatalf("expected ErrAPIKeyNotConfigured, got %v", err)
	}

	// 2. Save key + model -> DB must store ciphertext (no plaintext) and API returns masked key
	k := rawKey
	saved, err := aiSvc.UpdateSettings(ctx, userID, &k, ai.ModelGemini25Flash)
	if err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if !saved.HasAPIKey || saved.PreferredModel != ai.ModelGemini25Flash {
		t.Fatalf("unexpected saved DTO: %+v", saved)
	}
	if saved.MaskedAPIKey != "AIzaSy**********9xQk" || strings.Contains(saved.MaskedAPIKey, rawKey) {
		t.Fatalf("unexpected masked key: %q", saved.MaskedAPIKey)
	}

	var encBytes, nonceBytes []byte
	if err := pool.QueryRow(ctx,
		`SELECT gemini_api_key_enc, gemini_api_key_nonce FROM users WHERE id = $1`, userID,
	).Scan(&encBytes, &nonceBytes); err != nil {
		t.Fatalf("query raw encrypted bytes: %v", err)
	}
	if len(encBytes) == 0 || bytes.Contains(encBytes, []byte(rawKey)) || bytes.Contains(encBytes, []byte("AIzaSy")) {
		t.Fatalf("ciphertext must not contain plaintext key")
	}

	// 3. Model-only update preserves existing encrypted key
	updatedModel, err := aiSvc.UpdateSettings(ctx, userID, nil, ai.ModelGemini25Pro)
	if err != nil || !updatedModel.HasAPIKey || updatedModel.PreferredModel != ai.ModelGemini25Pro || updatedModel.MaskedAPIKey != "AIzaSy**********9xQk" {
		t.Fatalf("model-only update broke key: %+v err=%v", updatedModel, err)
	}

	// 4. TestConnection succeeds with stored key and rejects bad override key without leaking it
	res, err := aiSvc.TestConnection(ctx, userID, "", "")
	if err != nil || !res.Connected || res.Model != ai.ModelGemini25Pro {
		t.Fatalf("expected connected=true, got %+v err=%v", res, err)
	}
	if _, err := aiSvc.TestConnection(ctx, userID, "AIzaSyWrongKey000000", ""); !errors.Is(err, ai.ErrGeminiAuthFailed) {
		t.Fatalf("expected ErrGeminiAuthFailed, got %v", err)
	}

	// 5. Delete key clears ciphertext
	if err := aiSvc.DeleteAPIKey(ctx, userID); err != nil {
		t.Fatalf("delete api key: %v", err)
	}
	afterDel, err := aiSvc.GetSettings(ctx, userID)
	if err != nil || afterDel.HasAPIKey || afterDel.MaskedAPIKey != "" {
		t.Fatalf("expected cleared key after delete, got %+v err=%v", afterDel, err)
	}
}

//go:build integration

package transfer_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/transfer"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestTransferIntegration_StreamingExportFormulaEscapeDedupAndRollback(t *testing.T) {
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
	metaSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(metaSvc.SeedDefaultsForUser)

	reg, err := authSvc.Register(ctx, fmt.Sprintf("csv-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "CSVUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID
	accounts, _ := metaSvc.ListAccounts(ctx, userID, false)

	svc := transfer.NewService(pool)

	// 1. Partial error CSV -> MUST roll back entire batch (0 rows inserted)
	badCSV := strings.Join([]string{
		"日期,類型,金額,幣別,類別,備註",
		"2026-12-01,EXPENSE,250,TWD,餐飲,合法列",
		"2026-12-02,EXPENSE,NOT_A_NUMBER,TWD,餐飲,錯誤列",
	}, "\n")
	if _, err := svc.CommitTransactionsCSV(ctx, userID, &accounts[0].ID, badCSV, nil); !errors.Is(err, transfer.ErrImportValidationFailed) {
		t.Fatalf("expected ErrImportValidationFailed, got %v", err)
	}
	var countAfterBad int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&countAfterBad); err != nil {
		t.Fatalf("count tx after bad import: %v", err)
	}
	if countAfterBad != 0 {
		t.Fatalf("expected 0 rows after failed batch import, got %d", countAfterBad)
	}

	// 2. Valid CSV with formula-injection payload in note -> imports cleanly with source='IMPORT'
	goodCSV := strings.Join([]string{
		"日期,類型,金額,幣別,類別,備註",
		"2026-12-01,EXPENSE,185,TWD,餐飲,=SUM(1+1)",
		"2026-12-02,INCOME,50000,TWD,薪資,月薪入帳",
	}, "\n")
	res1, err := svc.CommitTransactionsCSV(ctx, userID, &accounts[0].ID, goodCSV, nil)
	if err != nil || res1.ImportedCount != 2 || res1.DuplicateCount != 0 {
		t.Fatalf("1st commit unexpected: res=%+v err=%v", res1, err)
	}

	// 3. Re-importing same CSV -> strictly deduplicated (0 imported, 2 duplicates)
	res2, err := svc.CommitTransactionsCSV(ctx, userID, &accounts[0].ID, goodCSV, nil)
	if err != nil || res2.ImportedCount != 0 || res2.DuplicateCount != 2 {
		t.Fatalf("2nd commit dedup failed: res=%+v err=%v", res2, err)
	}

	// 4. Streaming CSV export -> starts with UTF-8 BOM and escapes '=SUM(1+1)' to ''=SUM(1+1)'
	var buf bytes.Buffer
	if err := svc.StreamExportTransactionsCSV(ctx, userID, "", "", &buf); err != nil {
		t.Fatalf("stream export csv: %v", err)
	}
	rawBytes := buf.Bytes()
	if !bytes.HasPrefix(rawBytes, transfer.UTF8BOM) {
		t.Fatalf("expected UTF-8 BOM prefix on exported CSV")
	}
	exported := string(rawBytes)
	if !strings.Contains(exported, "'=SUM(1+1)") {
		t.Fatalf("expected formula payload to be escaped in exported CSV: %s", exported)
	}
	if !strings.Contains(exported, "IMPORT") {
		t.Fatalf("expected IMPORT source marker in exported CSV: %s", exported)
	}
}

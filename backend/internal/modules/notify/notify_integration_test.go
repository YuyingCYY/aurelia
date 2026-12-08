//go:build integration

package notify_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/notify"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

type recordingSender struct {
	fail bool
	sent []notify.Message
}

func (r *recordingSender) Send(_ context.Context, _ string, _ notify.ChannelConfig, msg notify.Message) error {
	if r.fail {
		return fmt.Errorf("%w: simulated webhook timeout", notify.ErrDeliveryFailed)
	}
	r.sent = append(r.sent, msg)
	return nil
}

func TestNotifyIntegration_EncryptedStorageIDORAndAsynqRetry(t *testing.T) {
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

	userA, err := authSvc.Register(ctx, fmt.Sprintf("notify-a-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "NotifyA", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register user A: %v", err)
	}
	userB, err := authSvc.Register(ctx, fmt.Sprintf("notify-b-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "NotifyB", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register user B: %v", err)
	}

	sender := &recordingSender{}
	svc := notify.NewService(pool, cipher, sender)

	const secretWebhook = "https://discord.com/api/webhooks/111222333/VerySecretTokenABC999"
	created, err := svc.CreateChannel(ctx, userA.User.ID, notify.CreateChannelInput{
		ChannelType:   notify.ChannelDiscordWebhook,
		Name:          "Discord 財務頻道",
		Config:        notify.ChannelConfig{WebhookURL: secretWebhook},
		EnabledEvents: []string{notify.EventBudgetAlert, notify.EventLoanPayoff},
	})
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if strings.Contains(created.MaskedTarget, "VerySecretToken") {
		t.Fatalf("masked target leaked secret: %q", created.MaskedTarget)
	}

	// Verify DB ciphertext contains no plaintext webhook URL
	var encBytes []byte
	if err := pool.QueryRow(ctx, `SELECT config_enc FROM notification_channels WHERE id = $1`, created.ID).Scan(&encBytes); err != nil {
		t.Fatalf("query raw config_enc: %v", err)
	}
	if bytes.Contains(encBytes, []byte("VerySecretToken")) || bytes.Contains(encBytes, []byte("discord.com")) {
		t.Fatalf("config_enc must not contain plaintext webhook URL")
	}

	// Verify IDOR isolation: User B cannot test or delete User A's channel
	chID := uuid.MustParse(created.ID)
	if err := svc.TestChannel(ctx, userB.User.ID, chID); !errors.Is(err, notify.ErrChannelNotFound) {
		t.Fatalf("expected ErrChannelNotFound for cross-tenant test, got %v", err)
	}
	if err := svc.DeleteChannel(ctx, userB.User.ID, chID); !errors.Is(err, notify.ErrChannelNotFound) {
		t.Fatalf("expected ErrChannelNotFound for cross-tenant delete, got %v", err)
	}

	// Verify Asynq task handler executes dispatch and returns error on webhook failure (triggering Asynq retry)
	taskHandler := notify.HandleAlertTask(svc)
	payloadBytes, _ := json.Marshal(notify.AlertTaskPayload{
		UserID: userA.User.ID,
		Message: notify.Message{
			EventType: notify.EventLoanPayoff,
			Title:     "房貸已清償",
			Body:      "恭喜完成最後一期扣款",
			Severity:  "INFO",
		},
	})
	task := asynq.NewTask(notify.TaskTypeSendNotification, payloadBytes)

	// 1. Failing webhook returns error -> Asynq retries asynchronously without affecting core transaction
	sender.fail = true
	if err := taskHandler(ctx, task); err == nil {
		t.Fatalf("expected error on failing webhook so Asynq schedules retry")
	}

	// 2. Recovered webhook succeeds
	sender.fail = false
	if err := taskHandler(ctx, task); err != nil {
		t.Fatalf("expected successful dispatch after recovery, got %v", err)
	}
	if len(sender.sent) != 1 || sender.sent[0].Title != "房貸已清償" {
		t.Fatalf("expected 1 dispatched message, got %+v", sender.sent)
	}
}

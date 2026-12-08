package notify

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestValidateAndMaskConfig(t *testing.T) {
	t.Run("discord webhook masked without leaking token", func(t *testing.T) {
		secretURL := "https://discord.com/api/webhooks/1234567890/SuperSecretTokenXYZ9876"
		cfg := ChannelConfig{WebhookURL: secretURL}
		if err := ValidateConfig(ChannelDiscordWebhook, cfg); err != nil {
			t.Fatalf("expected valid discord config, got %v", err)
		}
		masked := MaskConfig(ChannelDiscordWebhook, cfg)
		if strings.Contains(masked, "SuperSecretToken") || !strings.Contains(masked, "discord.com") {
			t.Fatalf("unexpected masked discord target: %q", masked)
		}
	})

	t.Run("telegram bot masked without leaking full token", func(t *testing.T) {
		cfg := ChannelConfig{BotToken: "123456789:AAHSuperSecretTelegramToken", ChatID: "-100998877"}
		if err := ValidateConfig(ChannelTelegramBot, cfg); err != nil {
			t.Fatalf("expected valid telegram config, got %v", err)
		}
		masked := MaskConfig(ChannelTelegramBot, cfg)
		if strings.Contains(masked, "SuperSecretTelegram") || !strings.Contains(masked, "-100998877") {
			t.Fatalf("unexpected masked telegram target: %q", masked)
		}
	})

	t.Run("email masked cleanly", func(t *testing.T) {
		cfg := ChannelConfig{ToEmail: "alice.chen@example.com"}
		if err := ValidateConfig(ChannelEmail, cfg); err != nil {
			t.Fatalf("expected valid email config, got %v", err)
		}
		masked := MaskConfig(ChannelEmail, cfg)
		if masked != "al***@example.com" {
			t.Fatalf("expected al***@example.com, got %q", masked)
		}
	})

	t.Run("rejects invalid configs", func(t *testing.T) {
		if err := ValidateConfig(ChannelDiscordWebhook, ChannelConfig{WebhookURL: "ftp://bad"}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for bad discord url, got %v", err)
		}
		if err := ValidateConfig(ChannelTelegramBot, ChannelConfig{BotToken: "only-token"}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for missing chat_id, got %v", err)
		}
		if err := ValidateConfig(ChannelEmail, ChannelConfig{ToEmail: "not-an-email"}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for invalid email, got %v", err)
		}
		if err := ValidateConfig("SLACK", ChannelConfig{}); !errors.Is(err, ErrInvalidChannelType) {
			t.Fatalf("expected ErrInvalidChannelType, got %v", err)
		}
	})
}

func TestHTTPSender_DiscordAndTelegram(t *testing.T) {
	t.Run("discord webhook success", func(t *testing.T) {
		var capturedURL string
		var capturedBody []byte
		sender := &HTTPSender{
			Client: &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					capturedURL = req.URL.String()
					capturedBody, _ = io.ReadAll(req.Body)
					return &http.Response{
						StatusCode: http.StatusNoContent,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewReader(nil)),
					}, nil
				}),
			},
		}
		err := sender.Send(context.Background(), ChannelDiscordWebhook, ChannelConfig{
			WebhookURL: "https://discord.com/api/webhooks/1/secret",
		}, Message{EventType: EventBudgetAlert, Title: "預算達 80%", Body: "餐飲預算已達 80%", Severity: "WARN"})
		if err != nil {
			t.Fatalf("unexpected discord send error: %v", err)
		}
		if capturedURL != "https://discord.com/api/webhooks/1/secret" || !bytes.Contains(capturedBody, []byte("預算達 80%")) {
			t.Fatalf("unexpected discord request: url=%q body=%s", capturedURL, string(capturedBody))
		}
	})

	t.Run("webhook timeout or 500 returns ErrDeliveryFailed for Asynq retry", func(t *testing.T) {
		sender := &HTTPSender{
			Client: &http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusServiceUnavailable,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewBufferString("down")),
					}, nil
				}),
			},
			TelegramBaseURL: "https://mock.telegram.local",
		}
		err := sender.Send(context.Background(), ChannelTelegramBot, ChannelConfig{
			BotToken: "12345:token",
			ChatID:   "999",
		}, Message{EventType: EventJobFailure, Title: "排程失敗", Body: "台股同步失敗"})
		if !errors.Is(err, ErrDeliveryFailed) {
			t.Fatalf("expected ErrDeliveryFailed, got %v", err)
		}
	})
}

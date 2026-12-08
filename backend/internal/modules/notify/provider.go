package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

const (
	ChannelDiscordWebhook = "DISCORD_WEBHOOK"
	ChannelTelegramBot    = "TELEGRAM_BOT"
	ChannelEmail          = "EMAIL"

	EventBudgetAlert = "BUDGET_ALERT"
	EventLoanPayoff  = "LOAN_PAYOFF"
	EventJobFailure  = "JOB_FAILURE"
	EventTest        = "TEST"
)

var (
	ErrInvalidChannelType = errors.New("unsupported notification channel type")
	ErrInvalidConfig      = errors.New("invalid notification channel configuration")
	ErrChannelNotFound    = errors.New("notification channel not found")
	ErrDeliveryFailed     = errors.New("notification delivery failed")
)

var AllowedChannelTypes = map[string]bool{
	ChannelDiscordWebhook: true,
	ChannelTelegramBot:    true,
	ChannelEmail:          true,
}

var AllowedEvents = map[string]bool{
	EventBudgetAlert: true,
	EventLoanPayoff:  true,
	EventJobFailure:  true,
}

// ChannelConfig holds sensitive destination credentials that are encrypted at rest with AES-256-GCM.
type ChannelConfig struct {
	WebhookURL string `json:"webhook_url,omitempty"`
	BotToken   string `json:"bot_token,omitempty"`
	ChatID     string `json:"chat_id,omitempty"`
	ToEmail    string `json:"to_email,omitempty"`
	SMTPHost   string `json:"smtp_host,omitempty"`
	SMTPPort   string `json:"smtp_port,omitempty"`
	SMTPUser   string `json:"smtp_user,omitempty"`
	SMTPPass   string `json:"smtp_pass,omitempty"`
	FromEmail  string `json:"from_email,omitempty"`
}

// Message is a provider-agnostic alert payload dispatched asynchronously.
type Message struct {
	EventType string `json:"event_type"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Severity  string `json:"severity,omitempty"` // INFO | WARN | CRITICAL
}

// Sender dispatches a Message through a concrete notification channel.
type Sender interface {
	Send(ctx context.Context, channelType string, cfg ChannelConfig, msg Message) error
}

// ValidateConfig validates required fields per channel type.
func ValidateConfig(channelType string, cfg ChannelConfig) error {
	switch channelType {
	case ChannelDiscordWebhook:
		raw := strings.TrimSpace(cfg.WebhookURL)
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("%w: Discord Webhook URL 格式無效，需為 https:// 開頭", ErrInvalidConfig)
		}
		return nil
	case ChannelTelegramBot:
		if strings.TrimSpace(cfg.BotToken) == "" || strings.TrimSpace(cfg.ChatID) == "" {
			return fmt.Errorf("%w: Telegram Bot 需填寫 Bot Token 與 Chat ID", ErrInvalidConfig)
		}
		return nil
	case ChannelEmail:
		to := strings.TrimSpace(cfg.ToEmail)
		if to == "" || !strings.Contains(to, "@") {
			return fmt.Errorf("%w: Email 通知需填寫有效的收件人信箱", ErrInvalidConfig)
		}
		return nil
	default:
		return ErrInvalidChannelType
	}
}

// MaskConfig returns a safe display summary with secrets redacted.
func MaskConfig(channelType string, cfg ChannelConfig) string {
	switch channelType {
	case ChannelDiscordWebhook:
		raw := strings.TrimSpace(cfg.WebhookURL)
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "https://****"
		}
		path := strings.Trim(u.Path, "/")
		if len(path) <= 8 {
			return fmt.Sprintf("%s://%s/****", u.Scheme, u.Host)
		}
		return fmt.Sprintf("%s://%s/%s…%s", u.Scheme, u.Host, path[:4], path[len(path)-4:])
	case ChannelTelegramBot:
		tok := strings.TrimSpace(cfg.BotToken)
		maskedTok := "****"
		if len(tok) > 8 {
			maskedTok = tok[:4] + "****" + tok[len(tok)-4:]
		}
		return fmt.Sprintf("Bot %s · Chat %s", maskedTok, strings.TrimSpace(cfg.ChatID))
	case ChannelEmail:
		to := strings.TrimSpace(cfg.ToEmail)
		parts := strings.SplitN(to, "@", 2)
		if len(parts) != 2 || len(parts[0]) == 0 {
			return "***@***"
		}
		local := parts[0]
		if len(local) <= 2 {
			return local[:1] + "***@" + parts[1]
		}
		return local[:2] + "***@" + parts[1]
	default:
		return "****"
	}
}

// HTTPSender delivers notifications to Discord, Telegram, or Email SMTP with strict timeouts.
type HTTPSender struct {
	Client          *http.Client
	TelegramBaseURL string
}

func NewHTTPSender() *HTTPSender {
	return &HTTPSender{
		Client:          &http.Client{Timeout: 8 * time.Second},
		TelegramBaseURL: "https://api.telegram.org",
	}
}

func (s *HTTPSender) Send(ctx context.Context, channelType string, cfg ChannelConfig, msg Message) error {
	switch channelType {
	case ChannelDiscordWebhook:
		return s.sendDiscord(ctx, cfg, msg)
	case ChannelTelegramBot:
		return s.sendTelegram(ctx, cfg, msg)
	case ChannelEmail:
		return s.sendEmail(cfg, msg)
	default:
		return ErrInvalidChannelType
	}
}

func (s *HTTPSender) sendDiscord(ctx context.Context, cfg ChannelConfig, msg Message) error {
	color := 0xF59E0B // amber
	switch strings.ToUpper(msg.Severity) {
	case "CRITICAL":
		color = 0xEF4444
	case "INFO":
		color = 0x10B981
	}

	payload := map[string]any{
		"username": "Aurelia 財務預警",
		"embeds": []map[string]any{
			{
				"title":       msg.Title,
				"description": msg.Body,
				"color":       color,
				"timestamp":   time.Now().UTC().Format(time.RFC3339),
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%w: marshal discord payload: %v", ErrDeliveryFailed, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(cfg.WebhookURL), bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: build discord request", ErrDeliveryFailed)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: discord request failed", ErrDeliveryFailed)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: discord returned HTTP %d", ErrDeliveryFailed, resp.StatusCode)
	}
	return nil
}

func (s *HTTPSender) sendTelegram(ctx context.Context, cfg ChannelConfig, msg Message) error {
	base := strings.TrimRight(s.TelegramBaseURL, "/")
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, strings.TrimSpace(cfg.BotToken))
	payload := map[string]any{
		"chat_id": strings.TrimSpace(cfg.ChatID),
		"text":    fmt.Sprintf("【Aurelia】%s\n\n%s", msg.Title, msg.Body),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%w: marshal telegram payload", ErrDeliveryFailed)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: build telegram request", ErrDeliveryFailed)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: telegram request failed", ErrDeliveryFailed)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: telegram returned HTTP %d", ErrDeliveryFailed, resp.StatusCode)
	}
	return nil
}

func (s *HTTPSender) sendEmail(cfg ChannelConfig, msg Message) error {
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" {
		return fmt.Errorf("%w: SMTP 主機尚未設定", ErrDeliveryFailed)
	}
	port := strings.TrimSpace(cfg.SMTPPort)
	if port == "" {
		port = "587"
	}
	from := strings.TrimSpace(cfg.FromEmail)
	if from == "" {
		from = strings.TrimSpace(cfg.SMTPUser)
	}
	if from == "" {
		from = "noreply@aurelia.local"
	}
	var auth smtp.Auth
	if strings.TrimSpace(cfg.SMTPUser) != "" {
		auth = smtp.PlainAuth("", strings.TrimSpace(cfg.SMTPUser), cfg.SMTPPass, host)
	}
	body := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: [Aurelia] %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		from, strings.TrimSpace(cfg.ToEmail), msg.Title, msg.Body)
	if err := smtp.SendMail(host+":"+port, auth, from, []string{strings.TrimSpace(cfg.ToEmail)}, []byte(body)); err != nil {
		return fmt.Errorf("%w: smtp send failed", ErrDeliveryFailed)
	}
	return nil
}

package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
)

const currentChannelKeyVersion = int16(1)

func channelAAD(userID, channelID uuid.UUID) []byte {
	return []byte(fmt.Sprintf("%s:notification_channel:%s", userID.String(), channelID.String()))
}

type ChannelDTO struct {
	ID            string   `json:"id"`
	ChannelType   string   `json:"channel_type"`
	Name          string   `json:"name"`
	MaskedTarget  string   `json:"masked_target"`
	EnabledEvents []string `json:"enabled_events"`
	IsActive      bool     `json:"is_active"`
	LastSentAt    *string  `json:"last_sent_at,omitempty"`
	LastError     string   `json:"last_error,omitempty"`
	CreatedAt     string   `json:"created_at"`
}

type CreateChannelInput struct {
	ChannelType   string        `json:"channel_type"`
	Name          string        `json:"name"`
	Config        ChannelConfig `json:"config"`
	EnabledEvents []string      `json:"enabled_events"`
	IsActive      *bool         `json:"is_active"`
}

type UpdateChannelInput struct {
	Name          string         `json:"name"`
	Config        *ChannelConfig `json:"config,omitempty"`
	EnabledEvents []string       `json:"enabled_events"`
	IsActive      bool           `json:"is_active"`
}

type Service struct {
	q      *sqlc.Queries
	cipher *crypto.Cipher
	sender Sender
}

func NewService(pool *pgxpool.Pool, cipher *crypto.Cipher, sender Sender) *Service {
	if sender == nil {
		sender = NewHTTPSender()
	}
	return &Service{
		q:      sqlc.New(pool),
		cipher: cipher,
		sender: sender,
	}
}

func normalizeEvents(events []string) []string {
	if len(events) == 0 {
		return []string{EventBudgetAlert, EventLoanPayoff, EventJobFailure}
	}
	seen := make(map[string]bool, len(events))
	out := make([]string, 0, len(events))
	for _, e := range events {
		code := strings.ToUpper(strings.TrimSpace(e))
		if AllowedEvents[code] && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	if len(out) == 0 {
		return []string{EventBudgetAlert, EventLoanPayoff, EventJobFailure}
	}
	return out
}

func (s *Service) ListChannels(ctx context.Context, userID uuid.UUID) ([]ChannelDTO, error) {
	rows, err := s.q.ListNotificationChannelsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list notification channels: %w", err)
	}
	out := make([]ChannelDTO, 0, len(rows))
	for _, r := range rows {
		dto, err := s.toDTO(r)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, nil
}

func (s *Service) CreateChannel(ctx context.Context, userID uuid.UUID, in CreateChannelInput) (*ChannelDTO, error) {
	chType := strings.ToUpper(strings.TrimSpace(in.ChannelType))
	if !AllowedChannelTypes[chType] {
		return nil, ErrInvalidChannelType
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: 請輸入通知渠道名稱", ErrInvalidConfig)
	}
	if err := ValidateConfig(chType, in.Config); err != nil {
		return nil, err
	}

	id := uuid.New()
	plainJSON, err := json.Marshal(in.Config)
	if err != nil {
		return nil, fmt.Errorf("marshal channel config: %w", err)
	}
	ct, nonce, err := s.cipher.Encrypt(plainJSON, channelAAD(userID, id))
	if err != nil {
		return nil, fmt.Errorf("encrypt channel config: %w", err)
	}

	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	row, err := s.q.CreateNotificationChannel(ctx, sqlc.CreateNotificationChannelParams{
		ID:            id,
		UserID:        userID,
		ChannelType:   chType,
		Name:          name,
		ConfigEnc:     ct,
		ConfigNonce:   nonce,
		KeyVersion:    currentChannelKeyVersion,
		EnabledEvents: normalizeEvents(in.EnabledEvents),
		IsActive:      isActive,
	})
	if err != nil {
		return nil, fmt.Errorf("create notification channel: %w", err)
	}
	dto, err := s.toDTO(row)
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func (s *Service) UpdateChannel(ctx context.Context, userID, channelID uuid.UUID, in UpdateChannelInput) (*ChannelDTO, error) {
	existing, err := s.q.GetNotificationChannelByUserAndID(ctx, sqlc.GetNotificationChannelByUserAndIDParams{
		ID:     channelID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChannelNotFound
		}
		return nil, fmt.Errorf("load notification channel: %w", err)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = existing.Name
	}
	events := normalizeEvents(in.EnabledEvents)

	var updated sqlc.NotificationChannel
	if in.Config != nil {
		if err := ValidateConfig(existing.ChannelType, *in.Config); err != nil {
			return nil, err
		}
		plainJSON, err := json.Marshal(in.Config)
		if err != nil {
			return nil, fmt.Errorf("marshal channel config: %w", err)
		}
		ct, nonce, err := s.cipher.Encrypt(plainJSON, channelAAD(userID, channelID))
		if err != nil {
			return nil, fmt.Errorf("encrypt channel config: %w", err)
		}
		updated, err = s.q.UpdateNotificationChannelWithConfig(ctx, sqlc.UpdateNotificationChannelWithConfigParams{
			ID:            channelID,
			UserID:        userID,
			Name:          name,
			ConfigEnc:     ct,
			ConfigNonce:   nonce,
			KeyVersion:    currentChannelKeyVersion,
			EnabledEvents: events,
			IsActive:      in.IsActive,
		})
		if err != nil {
			return nil, fmt.Errorf("update notification channel config: %w", err)
		}
	} else {
		updated, err = s.q.UpdateNotificationChannel(ctx, sqlc.UpdateNotificationChannelParams{
			ID:            channelID,
			UserID:        userID,
			Name:          name,
			EnabledEvents: events,
			IsActive:      in.IsActive,
		})
		if err != nil {
			return nil, fmt.Errorf("update notification channel: %w", err)
		}
	}

	dto, err := s.toDTO(updated)
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func (s *Service) DeleteChannel(ctx context.Context, userID, channelID uuid.UUID) error {
	affected, err := s.q.DeleteNotificationChannelByUserAndID(ctx, sqlc.DeleteNotificationChannelByUserAndIDParams{
		ID:     channelID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete notification channel: %w", err)
	}
	if affected == 0 {
		return ErrChannelNotFound
	}
	return nil
}

func (s *Service) TestChannel(ctx context.Context, userID, channelID uuid.UUID) error {
	row, err := s.q.GetNotificationChannelByUserAndID(ctx, sqlc.GetNotificationChannelByUserAndIDParams{
		ID:     channelID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrChannelNotFound
		}
		return fmt.Errorf("load channel for test: %w", err)
	}

	cfg, err := s.decryptConfig(row)
	if err != nil {
		return err
	}

	msg := Message{
		EventType: EventTest,
		Title:     "Aurelia 測試通知成功",
		Body:      fmt.Sprintf("您的通知渠道「%s」已成功連線，未來將在預算達標、貸款清償或排程異常時自動推播提醒。", row.Name),
		Severity:  "INFO",
	}

	sendErr := s.sender.Send(ctx, row.ChannelType, cfg, msg)
	errText := ""
	if sendErr != nil {
		errText = sendErr.Error()
	}
	_ = s.q.RecordNotificationChannelDelivery(ctx, sqlc.RecordNotificationChannelDeliveryParams{
		ID:        row.ID,
		UserID:    row.UserID,
		LastError: errText,
	})
	return sendErr
}

// DispatchForUser sends an alert to all active channels of userID subscribed to msg.EventType.
// Returns an error if any channel fails so Asynq can automatically retry with exponential backoff.
func (s *Service) DispatchForUser(ctx context.Context, userID uuid.UUID, msg Message) error {
	rows, err := s.q.ListActiveNotificationChannelsForEvent(ctx, sqlc.ListActiveNotificationChannelsForEventParams{
		UserID:  userID,
		Column2: msg.EventType,
	})
	if err != nil {
		return fmt.Errorf("list active notification channels: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}

	var errs []error
	for _, row := range rows {
		cfg, decErr := s.decryptConfig(row)
		if decErr != nil {
			errs = append(errs, decErr)
			continue
		}
		sendErr := s.sender.Send(ctx, row.ChannelType, cfg, msg)
		errText := ""
		if sendErr != nil {
			errText = sendErr.Error()
			errs = append(errs, fmt.Errorf("channel %s: %w", row.ID, sendErr))
		}
		_ = s.q.RecordNotificationChannelDelivery(ctx, sqlc.RecordNotificationChannelDeliveryParams{
			ID:        row.ID,
			UserID:    row.UserID,
			LastError: errText,
		})
	}
	return errors.Join(errs...)
}

func (s *Service) decryptConfig(row sqlc.NotificationChannel) (ChannelConfig, error) {
	plain, err := s.cipher.Decrypt(row.ConfigEnc, row.ConfigNonce, channelAAD(row.UserID, row.ID))
	if err != nil {
		return ChannelConfig{}, fmt.Errorf("decrypt channel config: %w", err)
	}
	var cfg ChannelConfig
	if err := json.Unmarshal(plain, &cfg); err != nil {
		return ChannelConfig{}, fmt.Errorf("unmarshal channel config: %w", err)
	}
	return cfg, nil
}

func (s *Service) toDTO(row sqlc.NotificationChannel) (ChannelDTO, error) {
	cfg, err := s.decryptConfig(row)
	if err != nil {
		return ChannelDTO{}, err
	}
	var lastSent *string
	if row.LastSentAt.Valid {
		ts := row.LastSentAt.Time.UTC().Format(time.RFC3339)
		lastSent = &ts
	}
	events := row.EnabledEvents
	if events == nil {
		events = []string{}
	}
	return ChannelDTO{
		ID:            row.ID.String(),
		ChannelType:   row.ChannelType,
		Name:          row.Name,
		MaskedTarget:  MaskConfig(row.ChannelType, cfg),
		EnabledEvents: events,
		IsActive:      row.IsActive,
		LastSentAt:    lastSent,
		LastError:     row.LastError,
		CreatedAt:     row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}, nil
}

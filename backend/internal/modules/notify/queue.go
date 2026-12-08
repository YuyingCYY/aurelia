package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const TaskTypeSendNotification = "notify:send_alert"

type AlertTaskPayload struct {
	UserID  uuid.UUID `json:"user_id"`
	Message Message   `json:"message"`
}

// Enqueuer schedules asynchronous alert delivery so webhook latency/errors never impact core writes.
type Enqueuer interface {
	EnqueueAlert(ctx context.Context, userID uuid.UUID, msg Message) error
}

// AsynqEnqueuer pushes notification tasks to Redis-backed Asynq with automatic retries.
type AsynqEnqueuer struct {
	client *asynq.Client
}

func NewAsynqEnqueuer(redisURL string) (*AsynqEnqueuer, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, err
	}
	return &AsynqEnqueuer{client: asynq.NewClient(opt)}, nil
}

func (e *AsynqEnqueuer) Close() error {
	if e == nil || e.client == nil {
		return nil
	}
	return e.client.Close()
}

func (e *AsynqEnqueuer) EnqueueAlert(ctx context.Context, userID uuid.UUID, msg Message) error {
	if e == nil || e.client == nil {
		return nil
	}
	raw, err := json.Marshal(AlertTaskPayload{UserID: userID, Message: msg})
	if err != nil {
		return fmt.Errorf("marshal alert payload: %w", err)
	}
	task := asynq.NewTask(TaskTypeSendNotification, raw)
	_, err = e.client.EnqueueContext(ctx, task, asynq.MaxRetry(3), asynq.Timeout(15*time.Second))
	return err
}

// HandleAlertTask is registered on the Asynq worker mux to execute alert dispatches with retries.
func HandleAlertTask(svc *Service) func(ctx context.Context, t *asynq.Task) error {
	return func(ctx context.Context, t *asynq.Task) error {
		if svc == nil {
			return nil
		}
		var payload AlertTaskPayload
		if err := json.Unmarshal(t.Payload(), &payload); err != nil {
			return fmt.Errorf("invalid alert task payload: %w", asynq.SkipRetry)
		}
		return svc.DispatchForUser(ctx, payload.UserID, payload.Message)
	}
}

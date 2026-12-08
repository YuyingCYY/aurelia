-- name: ListNotificationChannelsByUser :many
SELECT id, user_id, channel_type, name, config_enc, config_nonce, key_version,
       enabled_events, is_active, last_sent_at, last_error, created_at, updated_at
FROM notification_channels
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: GetNotificationChannelByUserAndID :one
SELECT id, user_id, channel_type, name, config_enc, config_nonce, key_version,
       enabled_events, is_active, last_sent_at, last_error, created_at, updated_at
FROM notification_channels
WHERE id = $1 AND user_id = $2;

-- name: ListActiveNotificationChannelsForEvent :many
SELECT id, user_id, channel_type, name, config_enc, config_nonce, key_version,
       enabled_events, is_active, last_sent_at, last_error, created_at, updated_at
FROM notification_channels
WHERE user_id = $1
  AND is_active = TRUE
  AND $2::text = ANY(enabled_events)
ORDER BY created_at ASC;

-- name: CreateNotificationChannel :one
INSERT INTO notification_channels (
    id, user_id, channel_type, name, config_enc, config_nonce, key_version, enabled_events, is_active
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING id, user_id, channel_type, name, config_enc, config_nonce, key_version,
          enabled_events, is_active, last_sent_at, last_error, created_at, updated_at;

-- name: UpdateNotificationChannel :one
UPDATE notification_channels
SET name = $3,
    enabled_events = $4,
    is_active = $5,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, channel_type, name, config_enc, config_nonce, key_version,
          enabled_events, is_active, last_sent_at, last_error, created_at, updated_at;

-- name: UpdateNotificationChannelWithConfig :one
UPDATE notification_channels
SET name = $3,
    config_enc = $4,
    config_nonce = $5,
    key_version = $6,
    enabled_events = $7,
    is_active = $8,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, channel_type, name, config_enc, config_nonce, key_version,
          enabled_events, is_active, last_sent_at, last_error, created_at, updated_at;

-- name: RecordNotificationChannelDelivery :exec
UPDATE notification_channels
SET last_sent_at = CASE WHEN $3::text = '' THEN NOW() ELSE last_sent_at END,
    last_error = $3,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2;

-- name: DeleteNotificationChannelByUserAndID :execrows
DELETE FROM notification_channels
WHERE id = $1 AND user_id = $2;

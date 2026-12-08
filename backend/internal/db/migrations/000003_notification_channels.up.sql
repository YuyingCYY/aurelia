CREATE TABLE notification_channels (
    id             UUID PRIMARY KEY,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel_type   VARCHAR(24) NOT NULL CHECK (channel_type IN ('DISCORD_WEBHOOK', 'TELEGRAM_BOT', 'EMAIL')),
    name           VARCHAR(100) NOT NULL,
    config_enc     BYTEA NOT NULL,
    config_nonce   BYTEA NOT NULL,
    key_version    SMALLINT NOT NULL DEFAULT 1,
    enabled_events TEXT[] NOT NULL DEFAULT ARRAY['BUDGET_ALERT', 'LOAN_PAYOFF', 'JOB_FAILURE']::TEXT[],
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    last_sent_at   TIMESTAMPTZ,
    last_error     TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notification_channels_user_active
    ON notification_channels (user_id, is_active);

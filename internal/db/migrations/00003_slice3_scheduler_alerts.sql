-- +goose Up
ALTER TABLE workspaces
    ADD COLUMN telegram_bot_token_enc BYTEA NULL,
    ADD COLUMN telegram_chat_id TEXT NULL,
    ADD COLUMN discord_webhook_url_enc BYTEA NULL;

CREATE TABLE publish_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    post_target_id UUID NOT NULL REFERENCES post_targets(id) ON DELETE CASCADE,
    attempt_number INT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('success', 'transient_error', 'permanent_error', 'missed', 'stale_recovered')),
    http_status INT NULL,
    error_code TEXT NULL,
    detail TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_publish_logs_target ON publish_logs(post_target_id, created_at DESC);

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('publish_failed', 'missed_schedule', 'token_expiring', 'token_reconnect_required')),
    title_key TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_workspace_unread
    ON notifications(workspace_id, is_read, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS publish_logs;
ALTER TABLE workspaces
    DROP COLUMN IF EXISTS discord_webhook_url_enc,
    DROP COLUMN IF EXISTS telegram_chat_id,
    DROP COLUMN IF EXISTS telegram_bot_token_enc;

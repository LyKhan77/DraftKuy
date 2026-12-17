-- +goose Up
CREATE TABLE social_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    platform TEXT NOT NULL CHECK (platform IN ('x', 'instagram', 'tiktok')),
    external_account_id TEXT NOT NULL,
    username TEXT NOT NULL,
    display_name TEXT NOT NULL,
    avatar_url TEXT NULL,
    access_token_enc BYTEA NULL,
    refresh_token_enc BYTEA NULL,
    token_expires_at TIMESTAMPTZ NULL,
    health_status TEXT NOT NULL DEFAULT 'active'
        CHECK (health_status IN ('active', 'expiring_soon', 'reconnect_required')),
    last_error TEXT NULL,
    is_mock BOOLEAN NOT NULL DEFAULT FALSE,
    disconnected_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, platform, external_account_id)
);

CREATE INDEX idx_social_accounts_workspace_active
    ON social_accounts(workspace_id, platform)
    WHERE disconnected_at IS NULL;

CREATE TABLE media_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    uploaded_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    purpose TEXT NOT NULL DEFAULT 'library' CHECK (purpose IN ('library', 'cover')),
    storage_driver TEXT NOT NULL CHECK (storage_driver IN ('local', 's3')),
    storage_key TEXT NOT NULL,
    public_url TEXT NULL,
    original_filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    media_kind TEXT NOT NULL CHECK (media_kind IN ('image', 'video')),
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    width INT NULL,
    height INT NULL,
    duration_ms INT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_media_assets_workspace_purpose
    ON media_assets(workspace_id, purpose, created_at DESC);

CREATE TABLE posts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title TEXT NOT NULL DEFAULT '',
    base_caption TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'drafting'
        CHECK (status IN ('idea', 'drafting', 'ready', 'scheduled', 'publishing', 'posted', 'partial_failed', 'failed')),
    scheduled_at TIMESTAMPTZ NULL,
    published_at TIMESTAMPTZ NULL,
    board_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_posts_workspace_status ON posts(workspace_id, status, updated_at DESC, id DESC);
CREATE INDEX idx_posts_workspace_schedule
    ON posts(workspace_id, scheduled_at)
    WHERE scheduled_at IS NOT NULL;

CREATE TABLE post_media (
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media_assets(id) ON DELETE RESTRICT,
    position INT NOT NULL DEFAULT 0,
    alt_text TEXT NULL,
    PRIMARY KEY (post_id, media_id)
);

CREATE TABLE post_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    social_account_id UUID NOT NULL REFERENCES social_accounts(id) ON DELETE RESTRICT,
    caption_override TEXT NULL,
    media_ids_override JSONB NULL,
    platform_options JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'scheduled', 'publishing', 'posted', 'failed', 'missed')),
    attempt_count INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NULL,
    locked_at TIMESTAMPTZ NULL,
    remote_post_id TEXT NULL,
    remote_post_url TEXT NULL,
    last_error_code TEXT NULL,
    last_error_message TEXT NULL,
    posted_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (post_id, social_account_id)
);

CREATE INDEX idx_post_targets_due
    ON post_targets(next_attempt_at)
    WHERE status = 'scheduled' AND next_attempt_at IS NOT NULL;

CREATE INDEX idx_post_targets_locked
    ON post_targets(locked_at)
    WHERE status = 'publishing';

CREATE INDEX idx_post_targets_cover_media
    ON post_targets((platform_options->>'cover_media_id'))
    WHERE platform_options ? 'cover_media_id';

-- +goose Down
DROP TABLE IF EXISTS post_targets;
DROP TABLE IF EXISTS post_media;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS media_assets;
DROP TABLE IF EXISTS social_accounts;

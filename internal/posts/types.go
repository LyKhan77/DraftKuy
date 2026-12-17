package posts

import (
	"encoding/json"
	"time"

	"github.com/draftkuy/draftkuy/internal/media"
)

type PostMediaItem struct {
	PostID   string           `json:"post_id"`
	MediaID  string           `json:"media_id"`
	Position int              `json:"position"`
	AltText  *string          `json:"alt_text,omitempty"`
	Asset    media.MediaAsset `json:"asset"`
}

type PostTarget struct {
	ID               string          `json:"id"`
	PostID           string          `json:"post_id"`
	WorkspaceID      string          `json:"workspace_id"`
	SocialAccountID  string          `json:"social_account_id"`
	Platform         string          `json:"platform"`
	AccountUsername  string          `json:"account_username"`
	AccountName      string          `json:"account_display_name"`
	CaptionOverride  *string         `json:"caption_override,omitempty"`
	MediaIDsOverride []string        `json:"media_ids_override,omitempty"`
	PlatformOptions  json.RawMessage `json:"platform_options"`
	Status           string          `json:"status"`
	AttemptCount     int             `json:"attempt_count"`
	NextAttemptAt    *time.Time      `json:"next_attempt_at,omitempty"`
	RemotePostID     *string         `json:"remote_post_id,omitempty"`
	RemotePostURL    *string         `json:"remote_post_url,omitempty"`
	LastErrorCode    *string         `json:"last_error_code,omitempty"`
	LastErrorMessage *string         `json:"last_error_message,omitempty"`
	PostedAt         *time.Time      `json:"posted_at,omitempty"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type PublishLog struct {
	ID            string    `json:"id"`
	PostTargetID  string    `json:"post_target_id"`
	AttemptNumber int       `json:"attempt_number"`
	Outcome       string    `json:"outcome"`
	HTTPStatus    *int      `json:"http_status,omitempty"`
	ErrorCode     *string   `json:"error_code,omitempty"`
	Detail        string    `json:"detail"`
	CreatedAt     time.Time `json:"created_at"`
}

type Post struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspace_id"`
	AuthorID    string          `json:"author_id"`
	Title       string          `json:"title"`
	BaseCaption string          `json:"base_caption"`
	Status      string          `json:"status"`
	ScheduledAt *time.Time      `json:"scheduled_at,omitempty"`
	PublishedAt *time.Time      `json:"published_at,omitempty"`
	BoardOrder  int             `json:"board_order"`
	Media       []PostMediaItem `json:"media"`
	Targets     []PostTarget    `json:"targets"`
	PublishLogs []PublishLog    `json:"publish_logs,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type PostListPage struct {
	Items      []Post `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type BoardFilter struct {
	Status    string
	Platform  string
	AccountID string
	Query     string
	Limit     int
	Cursor    string
}

type TargetInput struct {
	SocialAccountID  string          `json:"social_account_id"`
	CaptionOverride  *string         `json:"caption_override"`
	MediaIDsOverride []string        `json:"media_ids_override"`
	PlatformOptions  json.RawMessage `json:"platform_options"`
}

type CreateInput struct {
	Title       string        `json:"title"`
	BaseCaption string        `json:"base_caption"`
	Status      string        `json:"status"`
	MediaIDs    []string      `json:"media_ids"`
	Targets     []TargetInput `json:"targets"`
}

type UpdateInput struct {
	ExpectedUpdatedAt *time.Time    `json:"expected_updated_at"`
	Title             *string       `json:"title"`
	BaseCaption       *string       `json:"base_caption"`
	Status            *string       `json:"status"`
	ScheduledAt       *time.Time    `json:"scheduled_at"`
	BoardOrder        *int          `json:"board_order"`
	MediaIDs          []string      `json:"media_ids"`
	ReplaceMedia      bool          `json:"replace_media"`
	Targets           []TargetInput `json:"targets"`
	ReplaceTargets    bool          `json:"replace_targets"`
}

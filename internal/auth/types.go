package auth

import (
	"fmt"
	"net/http"
	"time"
)

type AppError struct {
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	Meta       map[string]any `json:"meta,omitempty"`
	Issues     any            `json:"issues,omitempty"`
	HTTPStatus int            `json:"-"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewError(status int, code, msg string, meta map[string]any) *AppError {
	return &AppError{HTTPStatus: status, Code: code, Message: msg, Meta: meta}
}

type Workspace struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Timezone       string    `json:"timezone"`
	DefaultLocale  string    `json:"default_locale"`
	HasTelegram    bool      `json:"has_telegram"`
	TelegramChatID *string   `json:"telegram_chat_id,omitempty"`
	HasDiscord     bool      `json:"has_discord"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type User struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Locale      string    `json:"locale"`
	Theme       string    `json:"theme"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

type SessionUser struct {
	User      User      `json:"user"`
	Workspace Workspace `json:"workspace"`
}

type Invitation struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	Email       *string    `json:"email,omitempty"`
	Role        string     `json:"role"`
	ExpiresAt   time.Time  `json:"expires_at"`
	AcceptedAt  *time.Time `json:"accepted_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type SetupInput struct {
	WorkspaceName string `json:"workspace_name"`
	Timezone      string `json:"timezone"`
	Locale        string `json:"locale"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type PreferencesInput struct {
	Locale *string `json:"locale"`
	Theme  *string `json:"theme"`
}

type WorkspaceInput struct {
	Name              *string `json:"name"`
	Timezone          *string `json:"timezone"`
	DefaultLocale     *string `json:"default_locale"`
	TelegramBotToken  *string `json:"telegram_bot_token"`
	TelegramChatID    *string `json:"telegram_chat_id"`
	ClearTelegram     bool    `json:"clear_telegram"`
	DiscordWebhookURL *string `json:"discord_webhook_url"`
	ClearDiscord      bool    `json:"clear_discord"`
}

type CreateInviteInput struct {
	Email string `json:"email"`
}

type AcceptInviteInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

const (
	SessionCookieName = "draftkuy_session"
	SessionTTL        = 14 * 24 * time.Hour
	InviteTTL         = 48 * time.Hour
	MinPasswordLen    = 10
)

func ErrSetupDone() *AppError {
	return NewError(http.StatusForbidden, "SETUP_COMPLETED", "Initial setup has already been completed", nil)
}

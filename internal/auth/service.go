package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

type Service struct {
	pool   *pgxpool.Pool
	encKey []byte
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) SetEncryptionKey(key []byte) {
	s.encKey = append([]byte(nil), key...)
}

func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

func validatePassword(password string) *AppError {
	if len(password) < MinPasswordLen {
		return NewError(http.StatusUnprocessableEntity, "VALIDATION_PASSWORD_SHORT", "Password must be at least 10 characters", map[string]any{"min": MinPasswordLen})
	}
	return nil
}

func validateEmail(email string) (string, *AppError) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return "", NewError(http.StatusUnprocessableEntity, "VALIDATION_EMAIL_INVALID", "Email is required", nil)
	}
	if _, err := mail.ParseAddress(norm); err != nil {
		return "", NewError(http.StatusUnprocessableEntity, "VALIDATION_EMAIL_INVALID", "Invalid email format", nil)
	}
	return norm, nil
}

func makeSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugNonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "workspace"
	}
	return s
}

func (s *Service) createSessionTx(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	raw, hash, err := GenerateOpaqueToken()
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, hash, time.Now().UTC().Add(SessionTTL),
	)
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) InitialSetup(ctx context.Context, in SetupInput) (*SessionUser, string, error) {
	email, emailErr := validateEmail(in.Email)
	if emailErr != nil {
		return nil, "", emailErr
	}
	if pwErr := validatePassword(in.Password); pwErr != nil {
		return nil, "", pwErr
	}
	name := strings.TrimSpace(in.Name)
	wsName := strings.TrimSpace(in.WorkspaceName)
	if name == "" || wsName == "" {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Workspace name and user name are required", nil)
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_TIMEZONE", "Invalid IANA timezone", nil)
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "id"
	}
	if locale != "id" && locale != "en" {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_LOCALE", "Locale must be id or en", nil)
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(90421001)`); err != nil {
		return nil, "", err
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&existing); err != nil {
		return nil, "", err
	}
	if existing > 0 {
		return nil, "", ErrSetupDone()
	}

	var ws Workspace
	err = tx.QueryRow(ctx,
		`INSERT INTO workspaces (name, slug, timezone, default_locale)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, name, slug, timezone, default_locale, created_at, updated_at`,
		wsName, makeSlug(wsName), tz, locale,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale, &ws.CreatedAt, &ws.UpdatedAt)
	if err != nil {
		return nil, "", err
	}

	var user User
	err = tx.QueryRow(ctx,
		`INSERT INTO users (workspace_id, email, name, password_hash, role, locale, theme)
		 VALUES ($1, $2, $3, $4, 'owner', $5, 'dark')
		 RETURNING id, workspace_id, email, name, role, locale, theme, is_active, created_at`,
		ws.ID, email, name, hash, locale,
	).Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt)
	if err != nil {
		return nil, "", err
	}

	rawToken, err := s.createSessionTx(ctx, tx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &SessionUser{User: user, Workspace: ws}, rawToken, nil
}

func (s *Service) Login(ctx context.Context, in LoginInput) (*SessionUser, string, error) {
	email, emailErr := validateEmail(in.Email)
	if emailErr != nil {
		return nil, "", NewError(http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "Invalid email or password", nil)
	}

	var user User
	var passwordHash string
	var ws Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.workspace_id, u.email, u.name, u.password_hash, u.role, u.locale, u.theme, u.is_active, u.created_at,
		        w.id, w.name, w.slug, w.timezone, w.default_locale,
		        w.telegram_bot_token_enc IS NOT NULL, w.telegram_chat_id, w.discord_webhook_url_enc IS NOT NULL,
		        w.created_at, w.updated_at
		 FROM users u
		 JOIN workspaces w ON w.id = u.workspace_id
		 WHERE u.email = $1`,
		email,
	).Scan(
		&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &passwordHash, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt,
		&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale,
		&ws.HasTelegram, &ws.TelegramChatID, &ws.HasDiscord,
		&ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", NewError(http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "Invalid email or password", nil)
		}
		return nil, "", err
	}
	if !user.IsActive {
		return nil, "", NewError(http.StatusForbidden, "AUTH_ACCOUNT_DISABLED", "Account is disabled", nil)
	}
	ok, err := VerifyPassword(in.Password, passwordHash)
	if err != nil || !ok {
		return nil, "", NewError(http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "Invalid email or password", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)
	rawToken, err := s.createSessionTx(ctx, tx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &SessionUser{User: user, Workspace: ws}, rawToken, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (*SessionUser, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Authentication required", nil)
	}
	var su SessionUser
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.workspace_id, u.email, u.name, u.role, u.locale, u.theme, u.is_active, u.created_at,
		        w.id, w.name, w.slug, w.timezone, w.default_locale,
		        w.telegram_bot_token_enc IS NOT NULL, w.telegram_chat_id, w.discord_webhook_url_enc IS NOT NULL,
		        w.created_at, w.updated_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 JOIN workspaces w ON w.id = u.workspace_id
		 WHERE s.token_hash = $1 AND s.expires_at > NOW() AND u.is_active = TRUE`,
		HashToken(rawToken),
	).Scan(
		&su.User.ID, &su.User.WorkspaceID, &su.User.Email, &su.User.Name, &su.User.Role, &su.User.Locale, &su.User.Theme, &su.User.IsActive, &su.User.CreatedAt,
		&su.Workspace.ID, &su.Workspace.Name, &su.Workspace.Slug, &su.Workspace.Timezone, &su.Workspace.DefaultLocale,
		&su.Workspace.HasTelegram, &su.Workspace.TelegramChatID, &su.Workspace.HasDiscord,
		&su.Workspace.CreatedAt, &su.Workspace.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Session invalid or expired", nil)
		}
		return nil, err
	}
	return &su, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, HashToken(rawToken))
	return err
}

func (s *Service) UpdatePreferences(ctx context.Context, userID string, in PreferencesInput) (*User, error) {
	if in.Locale != nil && *in.Locale != "id" && *in.Locale != "en" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_LOCALE", "Locale must be id or en", nil)
	}
	if in.Theme != nil && *in.Theme != "dark" && *in.Theme != "light" && *in.Theme != "system" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_THEME", "Theme must be dark, light, or system", nil)
	}
	var user User
	err := s.pool.QueryRow(ctx,
		`UPDATE users
		 SET locale = COALESCE($2, locale),
		     theme = COALESCE($3, theme),
		     updated_at = NOW()
		 WHERE id = $1
		 RETURNING id, workspace_id, email, name, role, locale, theme, is_active, created_at`,
		userID, in.Locale, in.Theme,
	).Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Service) GetWorkspace(ctx context.Context, workspaceID string) (*Workspace, error) {
	var ws Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, slug, timezone, default_locale,
		        telegram_bot_token_enc IS NOT NULL, telegram_chat_id, discord_webhook_url_enc IS NOT NULL,
		        created_at, updated_at
		 FROM workspaces WHERE id = $1`,
		workspaceID,
	).Scan(
		&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale,
		&ws.HasTelegram, &ws.TelegramChatID, &ws.HasDiscord,
		&ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

func (s *Service) UpdateWorkspace(ctx context.Context, workspaceID string, in WorkspaceInput) (*Workspace, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Workspace name cannot be empty", nil)
	}
	if in.Timezone != nil {
		if _, err := time.LoadLocation(strings.TrimSpace(*in.Timezone)); err != nil {
			return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_TIMEZONE", "Invalid IANA timezone", nil)
		}
	}
	if in.DefaultLocale != nil && *in.DefaultLocale != "id" && *in.DefaultLocale != "en" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_LOCALE", "Locale must be id or en", nil)
	}

	var tgTokenEnc []byte
	if in.TelegramBotToken != nil && strings.TrimSpace(*in.TelegramBotToken) != "" {
		if len(s.encKey) != 32 {
			return nil, NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Encryption key unavailable", nil)
		}
		ct, err := Encrypt(s.encKey, []byte(strings.TrimSpace(*in.TelegramBotToken)))
		if err != nil {
			return nil, err
		}
		tgTokenEnc = ct
	}
	var discordEnc []byte
	if in.DiscordWebhookURL != nil && strings.TrimSpace(*in.DiscordWebhookURL) != "" {
		rawURL := strings.TrimSpace(*in.DiscordWebhookURL)
		if !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
			return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Discord webhook URL must use HTTPS", nil)
		}
		if len(s.encKey) != 32 {
			return nil, NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Encryption key unavailable", nil)
		}
		ct, err := Encrypt(s.encKey, []byte(rawURL))
		if err != nil {
			return nil, err
		}
		discordEnc = ct
	}

	var ws Workspace
	err := s.pool.QueryRow(ctx,
		`UPDATE workspaces
		 SET name = COALESCE($2, name),
		     timezone = COALESCE($3, timezone),
		     default_locale = COALESCE($4, default_locale),
		     telegram_bot_token_enc = CASE WHEN $5 THEN NULL WHEN $6::bytea IS NOT NULL THEN $6 ELSE telegram_bot_token_enc END,
		     telegram_chat_id = CASE WHEN $5 THEN NULL WHEN $7::text IS NOT NULL THEN NULLIF(BTRIM($7), '') ELSE telegram_chat_id END,
		     discord_webhook_url_enc = CASE WHEN $8 THEN NULL WHEN $9::bytea IS NOT NULL THEN $9 ELSE discord_webhook_url_enc END,
		     updated_at = NOW()
		 WHERE id = $1
		 RETURNING id, name, slug, timezone, default_locale,
		           telegram_bot_token_enc IS NOT NULL, telegram_chat_id, discord_webhook_url_enc IS NOT NULL,
		           created_at, updated_at`,
		workspaceID, in.Name, in.Timezone, in.DefaultLocale,
		in.ClearTelegram, tgTokenEnc, in.TelegramChatID,
		in.ClearDiscord, discordEnc,
	).Scan(
		&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale,
		&ws.HasTelegram, &ws.TelegramChatID, &ws.HasDiscord,
		&ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

func (s *Service) CreateInvite(ctx context.Context, workspaceID, actorID string, in CreateInviteInput) (*Invitation, string, error) {
	var emailPtr *string
	if strings.TrimSpace(in.Email) != "" {
		norm, appErr := validateEmail(in.Email)
		if appErr != nil {
			return nil, "", appErr
		}
		emailPtr = &norm
	}
	raw, hash, err := GenerateOpaqueToken()
	if err != nil {
		return nil, "", err
	}
	var inv Invitation
	err = s.pool.QueryRow(ctx,
		`INSERT INTO invitations (workspace_id, email, role, token_hash, invited_by, expires_at)
		 VALUES ($1, $2, 'member', $3, $4, $5)
		 RETURNING id, workspace_id, email, role, expires_at, accepted_at, created_at`,
		workspaceID, emailPtr, hash, actorID, time.Now().UTC().Add(InviteTTL),
	).Scan(&inv.ID, &inv.WorkspaceID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	return &inv, raw, nil
}

func (s *Service) AcceptInvite(ctx context.Context, rawToken string, in AcceptInviteInput) (*SessionUser, string, error) {
	email, emailErr := validateEmail(in.Email)
	if emailErr != nil {
		return nil, "", emailErr
	}
	if pwErr := validatePassword(in.Password); pwErr != nil {
		return nil, "", pwErr
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Name is required", nil)
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)

	var invID, workspaceID string
	var restrictedEmail *string
	err = tx.QueryRow(ctx,
		`UPDATE invitations
		 SET accepted_at = NOW()
		 WHERE token_hash = $1 AND accepted_at IS NULL AND expires_at > NOW()
		 RETURNING id, workspace_id, email`,
		HashToken(rawToken),
	).Scan(&invID, &workspaceID, &restrictedEmail)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", NewError(http.StatusGone, "INVITE_INVALID_OR_EXPIRED", "Invitation is invalid, used, or expired", nil)
		}
		return nil, "", err
	}
	if restrictedEmail != nil && *restrictedEmail != email {
		return nil, "", NewError(http.StatusForbidden, "INVITE_EMAIL_MISMATCH", "Email does not match invitation", nil)
	}

	var user User
	err = tx.QueryRow(ctx,
		`INSERT INTO users (workspace_id, email, name, password_hash, role, locale, theme)
		 VALUES ($1, $2, $3, $4, 'member', (SELECT default_locale FROM workspaces WHERE id = $1), 'dark')
		 RETURNING id, workspace_id, email, name, role, locale, theme, is_active, created_at`,
		workspaceID, email, name, hash,
	).Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, "", NewError(http.StatusConflict, "EMAIL_ALREADY_EXISTS", "Email already registered", nil)
		}
		return nil, "", fmt.Errorf("insert invited user: %w", err)
	}

	var ws Workspace
	err = tx.QueryRow(ctx,
		`SELECT id, name, slug, timezone, default_locale,
		        telegram_bot_token_enc IS NOT NULL, telegram_chat_id, discord_webhook_url_enc IS NOT NULL,
		        created_at, updated_at
		 FROM workspaces WHERE id = $1`,
		workspaceID,
	).Scan(
		&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale,
		&ws.HasTelegram, &ws.TelegramChatID, &ws.HasDiscord,
		&ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		return nil, "", err
	}

	rawSess, err := s.createSessionTx(ctx, tx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &SessionUser{User: user, Workspace: ws}, rawSess, nil
}

func (s *Service) ListTeam(ctx context.Context, workspaceID string) ([]User, []Invitation, error) {
	uRows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, email, name, role, locale, theme, is_active, created_at
		 FROM users WHERE workspace_id = $1 ORDER BY created_at ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer uRows.Close()

	users := make([]User, 0)
	for uRows.Next() {
		var u User
		if err := uRows.Scan(&u.ID, &u.WorkspaceID, &u.Email, &u.Name, &u.Role, &u.Locale, &u.Theme, &u.IsActive, &u.CreatedAt); err != nil {
			return nil, nil, err
		}
		users = append(users, u)
	}

	iRows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, email, role, expires_at, accepted_at, created_at
		 FROM invitations
		 WHERE workspace_id = $1 AND accepted_at IS NULL AND expires_at > NOW()
		 ORDER BY created_at DESC`,
		workspaceID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer iRows.Close()

	invites := make([]Invitation, 0)
	for iRows.Next() {
		var inv Invitation
		if err := iRows.Scan(&inv.ID, &inv.WorkspaceID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt); err != nil {
			return nil, nil, err
		}
		invites = append(invites, inv)
	}
	return users, invites, nil
}

func (s *Service) RevokeInvite(ctx context.Context, workspaceID, inviteID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM invitations WHERE id = $1 AND workspace_id = $2`, inviteID, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NewError(http.StatusNotFound, "INVITE_NOT_FOUND", "Invitation not found", nil)
	}
	return nil
}

func (s *Service) SetMemberActive(ctx context.Context, workspaceID, actorID, memberID string, active bool) error {
	if actorID == memberID {
		return NewError(http.StatusUnprocessableEntity, "CANNOT_MODIFY_SELF", "Owner cannot disable themselves", nil)
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE users SET is_active = $3, updated_at = NOW()
		 WHERE id = $1 AND workspace_id = $2 AND role = 'member'`,
		memberID, workspaceID, active,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NewError(http.StatusNotFound, "MEMBER_NOT_FOUND", "Member not found", nil)
	}
	if !active {
		_, _ = s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, memberID)
	}
	return nil
}

package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SocialAccount struct {
	ID                string     `json:"id"`
	WorkspaceID       string     `json:"workspace_id"`
	Platform          string     `json:"platform"`
	ExternalAccountID string     `json:"external_account_id"`
	Username          string     `json:"username"`
	DisplayName       string     `json:"display_name"`
	AvatarURL         *string    `json:"avatar_url,omitempty"`
	TokenExpiresAt    *time.Time `json:"token_expires_at,omitempty"`
	HealthStatus      string     `json:"health_status"`
	LastError         *string    `json:"last_error,omitempty"`
	IsMock            bool       `json:"is_mock"`
	DisconnectedAt    *time.Time `json:"disconnected_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type CreateMockInput struct {
	Platform    string `json:"platform"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type UpsertOAuthInput struct {
	ExternalAccountID string
	Username          string
	DisplayName       string
	AvatarURL         string
	AccessToken       string
	RefreshToken      string
	ExpiresAt         *time.Time
}

type AccountTokens struct {
	Account      SocialAccount
	AccessToken  string
	RefreshToken string
}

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

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Service) ListActive(ctx context.Context, workspaceID string) ([]SocialAccount, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, platform, external_account_id, username, display_name, avatar_url,
		        token_expires_at, health_status, last_error, is_mock, disconnected_at, created_at, updated_at
		 FROM social_accounts
		 WHERE workspace_id = $1 AND disconnected_at IS NULL
		 ORDER BY platform ASC, created_at ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SocialAccount, 0)
	for rows.Next() {
		var a SocialAccount
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.Platform, &a.ExternalAccountID, &a.Username, &a.DisplayName,
			&a.AvatarURL, &a.TokenExpiresAt, &a.HealthStatus, &a.LastError, &a.IsMock,
			&a.DisconnectedAt, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) GetByIDs(ctx context.Context, workspaceID string, ids []string) (map[string]SocialAccount, error) {
	out := make(map[string]SocialAccount)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, platform, external_account_id, username, display_name, avatar_url,
		        token_expires_at, health_status, last_error, is_mock, disconnected_at, created_at, updated_at
		 FROM social_accounts
		 WHERE workspace_id = $1 AND id = ANY($2::uuid[])`,
		workspaceID, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var a SocialAccount
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.Platform, &a.ExternalAccountID, &a.Username, &a.DisplayName,
			&a.AvatarURL, &a.TokenExpiresAt, &a.HealthStatus, &a.LastError, &a.IsMock,
			&a.DisconnectedAt, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out[a.ID] = a
	}
	return out, rows.Err()
}

func (s *Service) CreateMock(ctx context.Context, workspaceID string, in CreateMockInput) (*SocialAccount, error) {
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	if platform != "x" && platform != "instagram" && platform != "tiktok" {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Platform must be x, instagram, or tiktok", nil)
	}
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Username is required", nil)
	}
	display := strings.TrimSpace(in.DisplayName)
	if display == "" {
		display = username
	}
	extID := fmt.Sprintf("mock_%s_%s", platform, randomHex(6))

	var a SocialAccount
	err := s.pool.QueryRow(ctx,
		`INSERT INTO social_accounts (workspace_id, platform, external_account_id, username, display_name, health_status, is_mock)
		 VALUES ($1, $2, $3, $4, $5, 'active', TRUE)
		 RETURNING id, workspace_id, platform, external_account_id, username, display_name, avatar_url,
		           token_expires_at, health_status, last_error, is_mock, disconnected_at, created_at, updated_at`,
		workspaceID, platform, extID, username, display,
	).Scan(
		&a.ID, &a.WorkspaceID, &a.Platform, &a.ExternalAccountID, &a.Username, &a.DisplayName,
		&a.AvatarURL, &a.TokenExpiresAt, &a.HealthStatus, &a.LastError, &a.IsMock,
		&a.DisconnectedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Service) SoftDisconnect(ctx context.Context, workspaceID, accountID string) error {
	var activeCount int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*)
		 FROM post_targets pt
		 JOIN posts p ON p.id = pt.post_id
		 WHERE pt.workspace_id = $1
		   AND pt.social_account_id = $2
		   AND (p.status IN ('scheduled', 'publishing') OR pt.status IN ('scheduled', 'publishing'))`,
		workspaceID, accountID,
	).Scan(&activeCount)
	if err != nil {
		return err
	}
	if activeCount > 0 {
		return auth.NewError(http.StatusConflict, "ACCOUNT_HAS_ACTIVE_SCHEDULES", "Account still has active scheduled or publishing posts", map[string]any{"active_count": activeCount})
	}

	tag, err := s.pool.Exec(ctx,
		`UPDATE social_accounts
		 SET disconnected_at = NOW(),
		     access_token_enc = NULL,
		     refresh_token_enc = NULL,
		     token_expires_at = NULL,
		     updated_at = NOW()
		 WHERE id = $1 AND workspace_id = $2 AND disconnected_at IS NULL`,
		accountID, workspaceID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return auth.NewError(http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Social account not found", nil)
	}
	return nil
}

func (s *Service) encryptTokenPair(accessToken, refreshToken string) ([]byte, []byte, error) {
	if len(s.encKey) != 32 {
		return nil, nil, auth.NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Encryption key unavailable", nil)
	}
	var accEnc, refEnc []byte
	if accessToken != "" {
		ct, err := auth.Encrypt(s.encKey, []byte(accessToken))
		if err != nil {
			return nil, nil, err
		}
		accEnc = ct
	}
	if refreshToken != "" {
		ct, err := auth.Encrypt(s.encKey, []byte(refreshToken))
		if err != nil {
			return nil, nil, err
		}
		refEnc = ct
	}
	return accEnc, refEnc, nil
}

func (s *Service) UpsertOAuthAccount(ctx context.Context, workspaceID, platform string, in UpsertOAuthInput) (*SocialAccount, error) {
	p := strings.ToLower(strings.TrimSpace(platform))
	if p != "x" && p != "instagram" && p != "tiktok" {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Unsupported platform", nil)
	}
	extID := strings.TrimSpace(in.ExternalAccountID)
	username := strings.TrimSpace(in.Username)
	display := strings.TrimSpace(in.DisplayName)
	if extID == "" || username == "" {
		return nil, auth.NewError(http.StatusBadGateway, "OAUTH_EXCHANGE_FAILED", "Platform profile missing account ID or username", nil)
	}
	if display == "" {
		display = username
	}
	var avatarPtr *string
	if strings.TrimSpace(in.AvatarURL) != "" {
		av := strings.TrimSpace(in.AvatarURL)
		avatarPtr = &av
	}
	accEnc, refEnc, err := s.encryptTokenPair(in.AccessToken, in.RefreshToken)
	if err != nil {
		return nil, err
	}

	var a SocialAccount
	err = s.pool.QueryRow(ctx,
		`INSERT INTO social_accounts (
			workspace_id, platform, external_account_id, username, display_name, avatar_url,
			access_token_enc, refresh_token_enc, token_expires_at, health_status, last_error, is_mock, disconnected_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active', NULL, FALSE, NULL)
		ON CONFLICT (workspace_id, platform, external_account_id) DO UPDATE SET
			username = EXCLUDED.username,
			display_name = EXCLUDED.display_name,
			avatar_url = EXCLUDED.avatar_url,
			access_token_enc = EXCLUDED.access_token_enc,
			refresh_token_enc = COALESCE(EXCLUDED.refresh_token_enc, social_accounts.refresh_token_enc),
			token_expires_at = EXCLUDED.token_expires_at,
			health_status = 'active',
			last_error = NULL,
			is_mock = FALSE,
			disconnected_at = NULL,
			updated_at = NOW()
		RETURNING id, workspace_id, platform, external_account_id, username, display_name, avatar_url,
		          token_expires_at, health_status, last_error, is_mock, disconnected_at, created_at, updated_at`,
		workspaceID, p, extID, username, display, avatarPtr, accEnc, refEnc, in.ExpiresAt,
	).Scan(
		&a.ID, &a.WorkspaceID, &a.Platform, &a.ExternalAccountID, &a.Username, &a.DisplayName,
		&a.AvatarURL, &a.TokenExpiresAt, &a.HealthStatus, &a.LastError, &a.IsMock,
		&a.DisconnectedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Service) GetWithTokens(ctx context.Context, workspaceID, accountID string) (*AccountTokens, error) {
	if len(s.encKey) != 32 {
		return nil, auth.NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Encryption key unavailable", nil)
	}
	var out AccountTokens
	var accEnc, refEnc []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, workspace_id, platform, external_account_id, username, display_name, avatar_url,
		        token_expires_at, health_status, last_error, is_mock, disconnected_at, created_at, updated_at,
		        access_token_enc, refresh_token_enc
		 FROM social_accounts
		 WHERE id = $1 AND workspace_id = $2`,
		accountID, workspaceID,
	).Scan(
		&out.Account.ID, &out.Account.WorkspaceID, &out.Account.Platform, &out.Account.ExternalAccountID,
		&out.Account.Username, &out.Account.DisplayName, &out.Account.AvatarURL,
		&out.Account.TokenExpiresAt, &out.Account.HealthStatus, &out.Account.LastError,
		&out.Account.IsMock, &out.Account.DisconnectedAt, &out.Account.CreatedAt, &out.Account.UpdatedAt,
		&accEnc, &refEnc,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.NewError(http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Social account not found", nil)
		}
		return nil, err
	}
	if len(accEnc) > 0 {
		dec, err := auth.Decrypt(s.encKey, accEnc)
		if err != nil {
			return nil, err
		}
		out.AccessToken = string(dec)
	}
	if len(refEnc) > 0 {
		dec, err := auth.Decrypt(s.encKey, refEnc)
		if err != nil {
			return nil, err
		}
		out.RefreshToken = string(dec)
	}
	return &out, nil
}

func (s *Service) UpdateTokens(ctx context.Context, workspaceID, accountID, accessToken, refreshToken string, expiresAt *time.Time) (*SocialAccount, error) {
	accEnc, refEnc, err := s.encryptTokenPair(accessToken, refreshToken)
	if err != nil {
		return nil, err
	}
	var a SocialAccount
	err = s.pool.QueryRow(ctx,
		`UPDATE social_accounts
		 SET access_token_enc = COALESCE($3, access_token_enc),
		     refresh_token_enc = COALESCE($4, refresh_token_enc),
		     token_expires_at = $5,
		     health_status = 'active',
		     last_error = NULL,
		     updated_at = NOW()
		 WHERE id = $1 AND workspace_id = $2 AND disconnected_at IS NULL
		 RETURNING id, workspace_id, platform, external_account_id, username, display_name, avatar_url,
		           token_expires_at, health_status, last_error, is_mock, disconnected_at, created_at, updated_at`,
		accountID, workspaceID, accEnc, refEnc, expiresAt,
	).Scan(
		&a.ID, &a.WorkspaceID, &a.Platform, &a.ExternalAccountID, &a.Username, &a.DisplayName,
		&a.AvatarURL, &a.TokenExpiresAt, &a.HealthStatus, &a.LastError, &a.IsMock,
		&a.DisconnectedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.NewError(http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Social account not found", nil)
		}
		return nil, err
	}
	return &a, nil
}

func (s *Service) SetHealth(ctx context.Context, workspaceID, accountID, healthStatus, lastError string) error {
	var errPtr *string
	if strings.TrimSpace(lastError) != "" {
		msg := strings.TrimSpace(lastError)
		errPtr = &msg
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE social_accounts
		 SET health_status = $3, last_error = $4, updated_at = NOW()
		 WHERE id = $1 AND workspace_id = $2 AND disconnected_at IS NULL`,
		accountID, workspaceID, healthStatus, errPtr,
	)
	return err
}

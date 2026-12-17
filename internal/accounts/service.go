package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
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

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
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

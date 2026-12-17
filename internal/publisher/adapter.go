package publisher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/validator"
)

type TokenSet struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    *time.Time
}

type AccountProfile struct {
	ExternalAccountID string
	Username          string
	DisplayName       string
	AvatarURL         string
}

type PublishRequest struct {
	PostID          string
	TargetID        string
	PostTitle       string
	Caption         string
	Media           []validator.MediaInput
	PlatformOptions json.RawMessage
	CustomCover     *validator.MediaInput
}

type PublishResult struct {
	RemotePostID  string
	RemotePostURL string
}

type TransientError struct {
	HTTPStatus int
	Code       string
	Message    string
}

func (e *TransientError) Error() string {
	return fmt.Sprintf("transient(%d %s): %s", e.HTTPStatus, e.Code, e.Message)
}

type PermanentError struct {
	HTTPStatus int
	Code       string
	Message    string
}

func (e *PermanentError) Error() string {
	return fmt.Sprintf("permanent(%d %s): %s", e.HTTPStatus, e.Code, e.Message)
}

func IsTransient(err error) bool {
	var tErr *TransientError
	if errors.As(err, &tErr) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
}

type PublisherAdapter interface {
	Platform() string
	BuildAuthURL(state, codeChallenge, redirectURI string) string
	ExchangeCode(ctx context.Context, code, codeVerifier, redirectURI string) (TokenSet, AccountProfile, error)
	RefreshToken(ctx context.Context, refreshToken string) (TokenSet, error)
	ValidateDraft(ctx context.Context, account accounts.SocialAccount, caption string, media []validator.MediaInput, options json.RawMessage, customCover *validator.MediaInput) []validator.ValidationIssue
	Publish(ctx context.Context, accessToken string, account accounts.SocialAccount, req PublishRequest) (PublishResult, error)
}

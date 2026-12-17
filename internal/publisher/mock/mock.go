package mock

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/validator"
)

type Adapter struct {
	platform string
}

func New(platform string) *Adapter {
	return &Adapter{platform: strings.ToLower(strings.TrimSpace(platform))}
}

func (a *Adapter) Platform() string { return a.platform }

func (a *Adapter) BuildAuthURL(_, _, _ string) string { return "" }

func (a *Adapter) ExchangeCode(_ context.Context, _, _, _ string) (publisher.TokenSet, publisher.AccountProfile, error) {
	return publisher.TokenSet{}, publisher.AccountProfile{}, errors.New("mock adapter does not perform live OAuth exchange")
}

func (a *Adapter) RefreshToken(_ context.Context, _ string) (publisher.TokenSet, error) {
	return publisher.TokenSet{}, errors.New("mock adapter does not refresh live tokens")
}

func (a *Adapter) ValidateDraft(
	_ context.Context,
	account accounts.SocialAccount,
	caption string,
	media []validator.MediaInput,
	options json.RawMessage,
	customCover *validator.MediaInput,
) []validator.ValidationIssue {
	return validator.ValidateTarget("mock", validator.TargetInput{
		SocialAccountID: account.ID,
		Platform:        a.platform,
		Disconnected:    account.DisconnectedAt != nil,
		HealthStatus:    account.HealthStatus,
		Caption:         caption,
		Media:           media,
		PlatformOptions: options,
		CustomCover:     customCover,
	})
}

func (a *Adapter) Publish(ctx context.Context, _ string, account accounts.SocialAccount, req publisher.PublishRequest) (publisher.PublishResult, error) {
	issues := a.ValidateDraft(ctx, account, req.Caption, req.Media, req.PlatformOptions, req.CustomCover)
	if len(issues) > 0 {
		return publisher.PublishResult{}, &publisher.PermanentError{
			HTTPStatus: http.StatusUnprocessableEntity,
			Code:       issues[0].Code,
			Message:    "Draft failed mock platform validation",
		}
	}

	joined := req.PostTitle + " " + req.Caption
	if strings.Contains(joined, "[MOCK_DELAY_3S]") {
		select {
		case <-ctx.Done():
			return publisher.PublishResult{}, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	if strings.Contains(joined, "[MOCK_TRANSIENT]") {
		return publisher.PublishResult{}, &publisher.TransientError{
			HTTPStatus: http.StatusTooManyRequests,
			Code:       "MOCK_RATE_LIMIT",
			Message:    "Simulated transient rate limit error",
		}
	}
	if strings.Contains(joined, "[MOCK_PERMANENT]") {
		return publisher.PublishResult{}, &publisher.PermanentError{
			HTTPStatus: http.StatusBadRequest,
			Code:       "MOCK_REJECTED_CONTENT",
			Message:    "Simulated permanent content rejection",
		}
	}

	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	remoteID := fmt.Sprintf("mock_%s_%s", a.platform, hex.EncodeToString(buf))
	return publisher.PublishResult{
		RemotePostID:  remoteID,
		RemotePostURL: fmt.Sprintf("https://mock.draftkuy.local/%s/%s", a.platform, remoteID),
	}, nil
}

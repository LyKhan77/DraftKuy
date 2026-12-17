package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/validator"
)

type stubRefreshAdapter struct {
	platform string
	err      error
	nextTok  publisher.TokenSet
}

func (s *stubRefreshAdapter) Platform() string { return s.platform }
func (s *stubRefreshAdapter) BuildAuthURL(st, cc, ru string) string {
	return ""
}
func (s *stubRefreshAdapter) ExchangeCode(ctx context.Context, code, cv, ru string) (publisher.TokenSet, publisher.AccountProfile, error) {
	return publisher.TokenSet{}, publisher.AccountProfile{}, nil
}
func (s *stubRefreshAdapter) RefreshToken(ctx context.Context, rt string) (publisher.TokenSet, error) {
	if s.err != nil {
		return publisher.TokenSet{}, s.err
	}
	return s.nextTok, nil
}
func (s *stubRefreshAdapter) ValidateDraft(ctx context.Context, a accounts.SocialAccount, cap string, m []validator.MediaInput, opts json.RawMessage, cov *validator.MediaInput) []validator.ValidationIssue {
	return nil
}
func (s *stubRefreshAdapter) Publish(ctx context.Context, tok string, a accounts.SocialAccount, req publisher.PublishRequest) (publisher.PublishResult, error) {
	return publisher.PublishResult{}, nil
}

func TestWorkerTokenHealthMonitoringAndDeduplication(t *testing.T) {
	pool, store, mediaSvc, _, notifSvc, su, _, _, _ := setupSchedulerFixture(t)
	ctx := context.Background()
	encKey := []byte("0123456789abcdef0123456789abcdef")

	acctSvc := accounts.NewService(pool)
	acctSvc.SetEncryptionKey(encKey)

	// 1. Expiring in 3 days (no refresh needed yet) -> expiring_soon + single 24h deduplicated alert
	expSoon := time.Now().UTC().Add(3 * 24 * time.Hour)
	accSoon, err := acctSvc.UpsertOAuthAccount(ctx, su.Workspace.ID, "instagram", accounts.UpsertOAuthInput{
		ExternalAccountID: "ig_soon",
		Username:          "@soon.ig",
		DisplayName:       "Soon IG",
		AccessToken:       "tok-soon",
		ExpiresAt:         &expSoon,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Expired X token that succeeds auto-refresh -> recovered to active
	expRef := time.Now().UTC().Add(-1 * time.Hour)
	accRef, err := acctSvc.UpsertOAuthAccount(ctx, su.Workspace.ID, "x", accounts.UpsertOAuthInput{
		ExternalAccountID: "x_ref",
		Username:          "@ref_x",
		DisplayName:       "Ref X",
		AccessToken:       "tok-old",
		RefreshToken:      "ref-old",
		ExpiresAt:         &expRef,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 3. Expired TikTok token with failing refresh -> reconnect_required + alert
	expDead := time.Now().UTC().Add(-2 * time.Hour)
	accDead, err := acctSvc.UpsertOAuthAccount(ctx, su.Workspace.ID, "tiktok", accounts.UpsertOAuthInput{
		ExternalAccountID: "tt_dead",
		Username:          "@dead.tt",
		DisplayName:       "Dead TT",
		AccessToken:       "tok-dead",
		RefreshToken:      "ref-dead",
		ExpiresAt:         &expDead,
	})
	if err != nil {
		t.Fatal(err)
	}

	nextExp := time.Now().UTC().Add(30 * 24 * time.Hour)
	w := NewWorker(pool, store, mediaSvc, notifSvc, encKey, map[string]publisher.PublisherAdapter{
		"x":         &stubRefreshAdapter{platform: "x", nextTok: publisher.TokenSet{AccessToken: "tok-new", RefreshToken: "ref-new", ExpiresAt: &nextExp}},
		"instagram": &stubRefreshAdapter{platform: "instagram", err: errors.New("unused")},
		"tiktok":    &stubRefreshAdapter{platform: "tiktok", err: &publisher.PermanentError{Code: "INVALID_GRANT", Message: "revoked"}},
	})

	if err := w.CheckTokenHealth(ctx); err != nil {
		t.Fatal(err)
	}
	// Run twice to verify 24h notification deduplication
	if err := w.CheckTokenHealth(ctx); err != nil {
		t.Fatal(err)
	}

	byID, err := acctSvc.GetByIDs(ctx, su.Workspace.ID, []string{accSoon.ID, accRef.ID, accDead.ID})
	if err != nil {
		t.Fatal(err)
	}
	if byID[accSoon.ID].HealthStatus != "expiring_soon" {
		t.Fatalf("expected expiring_soon, got %s", byID[accSoon.ID].HealthStatus)
	}
	if byID[accRef.ID].HealthStatus != "active" {
		t.Fatalf("expected refreshed x token to stay active, got %s", byID[accRef.ID].HealthStatus)
	}
	if byID[accDead.ID].HealthStatus != "reconnect_required" {
		t.Fatalf("expected reconnect_required, got %s", byID[accDead.ID].HealthStatus)
	}

	page, err := notifSvc.List(ctx, su.Workspace.ID, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("expected exactly 2 deduplicated notifications (expiring + reconnect), got %d (%+v)", len(page.Items), page.Items)
	}
	var kinds = map[string]bool{}
	for _, n := range page.Items {
		kinds[n.Kind] = true
	}
	if !kinds["token_expiring"] || !kinds["token_reconnect_required"] {
		t.Fatalf("expected both token_expiring and token_reconnect_required notifications, got %+v", kinds)
	}
	_ = notifier.Notification{}
}

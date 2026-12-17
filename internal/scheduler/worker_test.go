package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/publisher/mock"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/draftkuy/draftkuy/internal/validator"
	"github.com/jackc/pgx/v5/pgxpool"
)

type spyAdapter struct {
	inner publisher.PublisherAdapter
	calls atomic.Int32
}

func (s *spyAdapter) Platform() string { return s.inner.Platform() }
func (s *spyAdapter) BuildAuthURL(st, cc, ru string) string {
	return s.inner.BuildAuthURL(st, cc, ru)
}
func (s *spyAdapter) ExchangeCode(ctx context.Context, code, cv, ru string) (publisher.TokenSet, publisher.AccountProfile, error) {
	return s.inner.ExchangeCode(ctx, code, cv, ru)
}
func (s *spyAdapter) RefreshToken(ctx context.Context, rt string) (publisher.TokenSet, error) {
	return s.inner.RefreshToken(ctx, rt)
}
func (s *spyAdapter) ValidateDraft(ctx context.Context, a accounts.SocialAccount, cap string, m []validator.MediaInput, opts json.RawMessage, cov *validator.MediaInput) []validator.ValidationIssue {
	return s.inner.ValidateDraft(ctx, a, cap, m, opts, cov)
}
func (s *spyAdapter) Publish(ctx context.Context, tok string, a accounts.SocialAccount, req publisher.PublishRequest) (publisher.PublishResult, error) {
	s.calls.Add(1)
	time.Sleep(40 * time.Millisecond)
	return s.inner.Publish(ctx, tok, a, req)
}

func setupSchedulerFixture(t *testing.T) (
	*pgxpool.Pool, storage.StorageProvider, *media.Service, *posts.Service, *notifier.Service,
	*auth.SessionUser, accounts.SocialAccount, accounts.SocialAccount, media.MediaAsset,
) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping scheduler integration test")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `TRUNCATE TABLE invitations, sessions, users, workspaces RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	encKey := []byte("0123456789abcdef0123456789abcdef")
	authSvc := auth.NewService(pool)
	su, _, err := authSvc.InitialSetup(ctx, auth.SetupInput{
		WorkspaceName: "SchedLab",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@sched.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatal(err)
	}
	acctSvc := accounts.NewService(pool)
	xAcc, _ := acctSvc.CreateMock(ctx, su.Workspace.ID, accounts.CreateMockInput{Platform: "x", Username: "@sched_x", DisplayName: "Sched X"})
	igAcc, _ := acctSvc.CreateMock(ctx, su.Workspace.ID, accounts.CreateMockInput{Platform: "instagram", Username: "@sched.ig", DisplayName: "Sched IG"})

	store, _ := storage.NewLocal(t.TempDir(), "http://localhost:8080", encKey)
	mediaSvc := media.NewService(pool, store)
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	asset, err := mediaSvc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "a.png", "library", media.VideoClientMeta{}, bytes.NewReader(pngBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	postSvc := posts.NewService(pool, mediaSvc)
	notifSvc := notifier.NewService(pool, encKey, "http://localhost:8080")
	return pool, store, mediaSvc, postSvc, notifSvc, su, *xAcc, *igAcc, *asset
}

func TestWorkerZeroDoublePostConcurrency(t *testing.T) {
	pool, store, mediaSvc, postSvc, notifSvc, su, xAcc, _, asset := setupSchedulerFixture(t)
	ctx := context.Background()

	p, err := postSvc.Create(ctx, su.Workspace.ID, su.User.ID, posts.CreateInput{
		Title:       "Concurrent Post",
		BaseCaption: "Race free check",
		MediaIDs:    []string{asset.ID},
		Targets:     []posts.TargetInput{{SocialAccountID: xAcc.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := postSvc.PublishNow(ctx, su.Workspace.ID, p.ID, &p.UpdatedAt); err != nil {
		t.Fatal(err)
	}

	spy := &spyAdapter{inner: mock.New("x")}
	w := NewWorker(pool, store, mediaSvc, notifSvc, []byte("0123456789abcdef0123456789abcdef"), map[string]publisher.PublisherAdapter{
		"x": spy,
	})

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = w.RunOnce(ctx)
		}()
	}
	wg.Wait()

	if spy.calls.Load() != 1 {
		t.Fatalf("expected exactly 1 publish invocation across 5 workers, got %d", spy.calls.Load())
	}
	got, err := postSvc.GetByID(ctx, su.Workspace.ID, p.ID)
	if err != nil || got.Status != "posted" || len(got.PublishLogs) != 1 || got.PublishLogs[0].Outcome != "success" {
		t.Fatalf("unexpected post after concurrent publish: %+v err=%v", got, err)
	}
}

func TestWorkerPartialFailureIdempotentRetryGraceAndStaleLock(t *testing.T) {
	pool, store, mediaSvc, postSvc, notifSvc, su, xAcc, igAcc, asset := setupSchedulerFixture(t)
	ctx := context.Background()

	badIG := "[MOCK_PERMANENT] Bad IG"
	p, err := postSvc.Create(ctx, su.Workspace.ID, su.User.ID, posts.CreateInput{
		Title:       "Dual Platform",
		BaseCaption: "Clean caption",
		MediaIDs:    []string{asset.ID},
		Targets: []posts.TargetInput{
			{SocialAccountID: xAcc.ID},
			{SocialAccountID: igAcc.ID, CaptionOverride: &badIG},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := postSvc.PublishNow(ctx, su.Workspace.ID, p.ID, &p.UpdatedAt); err != nil {
		t.Fatal(err)
	}

	xSpy := &spyAdapter{inner: mock.New("x")}
	igSpy := &spyAdapter{inner: mock.New("instagram")}
	w := NewWorker(pool, store, mediaSvc, notifSvc, []byte("0123456789abcdef0123456789abcdef"), map[string]publisher.PublisherAdapter{
		"x":         xSpy,
		"instagram": igSpy,
	})
	if err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}

	mid, err := postSvc.GetByID(ctx, su.Workspace.ID, p.ID)
	if err != nil || mid.Status != "partial_failed" {
		t.Fatalf("expected partial_failed, got %+v err=%v", mid, err)
	}

	// Fix IG override and retry -> X must NOT be republished (xSpy.calls stays 1)!
	goodIG := "Clean IG caption"
	if _, err := postSvc.Update(ctx, su.Workspace.ID, p.ID, posts.UpdateInput{
		Targets: []posts.TargetInput{{SocialAccountID: igAcc.ID, CaptionOverride: &goodIG}},
	}); err != nil {
		t.Fatalf("fix IG override failed: %v", err)
	}
	if _, err := postSvc.RetryFailed(ctx, su.Workspace.ID, p.ID); err != nil {
		t.Fatalf("RetryFailed failed: %v", err)
	}
	if err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if xSpy.calls.Load() != 1 || igSpy.calls.Load() != 2 {
		t.Fatalf("expected x=1 (idempotent) ig=2, got x=%d ig=%d", xSpy.calls.Load(), igSpy.calls.Load())
	}
	donePost, err := postSvc.GetByID(ctx, su.Workspace.ID, p.ID)
	if err != nil || donePost.Status != "posted" {
		t.Fatalf("expected posted after retry, got %+v err=%v", donePost, err)
	}

	// Transient backoff: attempts 1 (+1m), 2 (+5m), 3 (failed)
	trPost, _ := postSvc.Create(ctx, su.Workspace.ID, su.User.ID, posts.CreateInput{
		Title:       "Transient Post",
		BaseCaption: "[MOCK_TRANSIENT]",
		Targets:     []posts.TargetInput{{SocialAccountID: xAcc.ID}},
	})
	_, _ = postSvc.PublishNow(ctx, su.Workspace.ID, trPost.ID, &trPost.UpdatedAt)
	for attempt := 1; attempt <= 3; attempt++ {
		_, _ = pool.Exec(ctx, `UPDATE post_targets SET next_attempt_at = NOW() - INTERVAL '1 second' WHERE post_id = $1`, trPost.ID)
		if err := w.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	trAfter, _ := postSvc.GetByID(ctx, su.Workspace.ID, trPost.ID)
	if trAfter.Status != "failed" || trAfter.Targets[0].AttemptCount != 3 {
		t.Fatalf("expected failed after 3 transient attempts, got %+v", trAfter)
	}

	// Grace window >= 2h -> missed
	missedPost, _ := postSvc.Create(ctx, su.Workspace.ID, su.User.ID, posts.CreateInput{
		Title:       "Missed Post",
		BaseCaption: "Late",
		Targets:     []posts.TargetInput{{SocialAccountID: xAcc.ID}},
	})
	_, _ = postSvc.Schedule(ctx, su.Workspace.ID, missedPost.ID, time.Now().UTC().Add(-3*time.Hour), &missedPost.UpdatedAt)
	if err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	missedAfter, _ := postSvc.GetByID(ctx, su.Workspace.ID, missedPost.ID)
	if missedAfter.Status != "failed" || missedAfter.Targets[0].Status != "missed" {
		t.Fatalf("expected missed status after 2h grace window, got %+v", missedAfter)
	}

	// Stale lock recovery (>10m) -> failed without republishing
	stalePost, _ := postSvc.Create(ctx, su.Workspace.ID, su.User.ID, posts.CreateInput{
		Title:       "Stale Post",
		BaseCaption: "Crash mid-flight",
		Targets:     []posts.TargetInput{{SocialAccountID: xAcc.ID}},
	})
	_, _ = pool.Exec(ctx, `UPDATE posts SET status = 'publishing' WHERE id = $1`, stalePost.ID)
	_, _ = pool.Exec(ctx, `UPDATE post_targets SET status = 'publishing', locked_at = NOW() - INTERVAL '15 minutes' WHERE post_id = $1`, stalePost.ID)
	if err := w.RecoverStaleLocks(ctx); err != nil {
		t.Fatal(err)
	}
	staleAfter, _ := postSvc.GetByID(ctx, su.Workspace.ID, stalePost.ID)
	if staleAfter.Status != "failed" || staleAfter.Targets[0].LastErrorCode == nil || *staleAfter.Targets[0].LastErrorCode != "STALE_PUBLISH_LOCK" {
		t.Fatalf("expected STALE_PUBLISH_LOCK recovery, got %+v", staleAfter)
	}
}

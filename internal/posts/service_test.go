package posts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/storage"
)

func seedPostsFixture(t *testing.T) (
	*Service, *auth.SessionUser, []accounts.SocialAccount, []media.MediaAsset, func(string, ...any),
) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping posts integration test")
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
	authSvc := auth.NewService(pool)
	su, _, err := authSvc.InitialSetup(ctx, auth.SetupInput{
		WorkspaceName: "PostStudio",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@poststudio.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatal(err)
	}

	acctSvc := accounts.NewService(pool)
	xAcc, _ := acctSvc.CreateMock(ctx, su.Workspace.ID, accounts.CreateMockInput{Platform: "x", Username: "@post_x", DisplayName: "Post X"})
	igAcc, _ := acctSvc.CreateMock(ctx, su.Workspace.ID, accounts.CreateMockInput{Platform: "instagram", Username: "@post.ig", DisplayName: "Post IG"})

	store, _ := storage.NewLocal(t.TempDir(), "http://localhost:8080", []byte("0123456789abcdef0123456789abcdef"))
	mediaSvc := media.NewService(pool, store)
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 10, 10)))
	m1, err := mediaSvc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "a.png", "library", media.VideoClientMeta{}, bytes.NewReader(pngBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	m2, err := mediaSvc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "b.png", "library", media.VideoClientMeta{}, bytes.NewReader(pngBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}

	execSQL := func(q string, args ...any) {
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	return NewService(pool, mediaSvc), su, []accounts.SocialAccount{*xAcc, *igAcc}, []media.MediaAsset{*m1, *m2}, execSQL
}

func TestPostCRUDOverridesOptimisticLockAndDuplicate(t *testing.T) {
	svc, su, accts, assets, execSQL := seedPostsFixture(t)
	ctx := context.Background()

	xCap := "X short copy"
	igOpts := json.RawMessage(`{"share_to_feed":true}`)
	created, err := svc.Create(ctx, su.Workspace.ID, su.User.ID, CreateInput{
		Title:       "Launch Teaser",
		BaseCaption: "Base launch caption",
		Status:      "drafting",
		MediaIDs:    []string{assets[0].ID},
		Targets: []TargetInput{
			{SocialAccountID: accts[0].ID, CaptionOverride: &xCap},
			{SocialAccountID: accts[1].ID, MediaIDsOverride: []string{assets[0].ID, assets[1].ID}, PlatformOptions: igOpts},
		},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if len(created.Media) != 1 || len(created.Targets) != 2 {
		t.Fatalf("expected 1 base media + 2 targets, got media=%d targets=%d", len(created.Media), len(created.Targets))
	}

	// Optimistic lock mismatch -> 409 POST_CONFLICT
	stale := created.UpdatedAt.Add(-5 * time.Second)
	newTitle := "Conflict Title"
	_, err = svc.Update(ctx, su.Workspace.ID, created.ID, UpdateInput{
		ExpectedUpdatedAt: &stale,
		Title:             &newTitle,
	})
	var appErr *auth.AppError
	if !errors.As(err, &appErr) || appErr.Code != "POST_CONFLICT" {
		t.Fatalf("expected POST_CONFLICT, got %v", err)
	}

	// Valid update -> succeeds and bumps status to ready
	readyStatus := "ready"
	updated, err := svc.Update(ctx, su.Workspace.ID, created.ID, UpdateInput{
		ExpectedUpdatedAt: &created.UpdatedAt,
		Title:             &newTitle,
		Status:            &readyStatus,
	})
	if err != nil || updated.Title != newTitle || updated.Status != "ready" {
		t.Fatalf("Update failed: %+v err=%v", updated, err)
	}

	// Duplicate -> new drafting post with cloned overrides
	dup, err := svc.Duplicate(ctx, su.Workspace.ID, su.User.ID, updated.ID)
	if err != nil || dup.ID == updated.ID || dup.Status != "drafting" || len(dup.Targets) != 2 {
		t.Fatalf("Duplicate failed: %+v err=%v", dup, err)
	}

	// Publishing lock rejects Update and Delete (409 POST_PUBLISHING_LOCKED)
	execSQL(`UPDATE posts SET status = 'publishing' WHERE id = $1`, updated.ID)
	if _, err := svc.Update(ctx, su.Workspace.ID, updated.ID, UpdateInput{Title: &newTitle}); !errors.As(err, &appErr) || appErr.Code != "POST_PUBLISHING_LOCKED" {
		t.Fatalf("expected POST_PUBLISHING_LOCKED on Update, got %v", err)
	}
	if err := svc.Delete(ctx, su.Workspace.ID, updated.ID); !errors.As(err, &appErr) || appErr.Code != "POST_PUBLISHING_LOCKED" {
		t.Fatalf("expected POST_PUBLISHING_LOCKED on Delete, got %v", err)
	}

	// Posted archive blocks Update (409 POST_ALREADY_POSTED) but allows Delete
	execSQL(`UPDATE posts SET status = 'posted', published_at = NOW() WHERE id = $1`, updated.ID)
	if _, err := svc.Update(ctx, su.Workspace.ID, updated.ID, UpdateInput{Title: &newTitle}); !errors.As(err, &appErr) || appErr.Code != "POST_ALREADY_POSTED" {
		t.Fatalf("expected POST_ALREADY_POSTED on Update, got %v", err)
	}
	if err := svc.Delete(ctx, su.Workspace.ID, updated.ID); err != nil {
		t.Fatalf("expected Delete on posted local archive to succeed, got %v", err)
	}

	// Board cursor list & Calendar 62-day range validation
	boardPage, err := svc.ListBoard(ctx, su.Workspace.ID, BoardFilter{Limit: 10})
	if err != nil || len(boardPage.Items) != 1 || boardPage.Items[0].ID != dup.ID {
		t.Fatalf("unexpected ListBoard result: %+v err=%v", boardPage, err)
	}
	now := time.Now().UTC()
	if _, err := svc.ListCalendar(ctx, su.Workspace.ID, now, now.Add(70*24*time.Hour)); !errors.As(err, &appErr) || appErr.Code != "VALIDATION_INVALID_OPTION" {
		t.Fatalf("expected >62 day calendar range to be rejected, got %v", err)
	}
}

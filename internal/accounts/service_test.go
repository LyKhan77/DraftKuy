package accounts

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/db"
)

func TestMockAccountsListAndSoftDisconnect(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping accounts integration test")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, `TRUNCATE TABLE invitations, sessions, users, workspaces RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(pool)
	su, _, err := authSvc.InitialSetup(ctx, auth.SetupInput{
		WorkspaceName: "AcctStudio",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@acct.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := NewService(pool)
	x1, err := svc.CreateMock(ctx, su.Workspace.ID, CreateMockInput{Platform: "x", Username: "@kopikuy_x", DisplayName: "KopiKuy X"})
	if err != nil {
		t.Fatalf("CreateMock X failed: %v", err)
	}
	x2, err := svc.CreateMock(ctx, su.Workspace.ID, CreateMockInput{Platform: "x", Username: "@kopikuy_alt", DisplayName: "KopiKuy Alt"})
	if err != nil || x1.ID == x2.ID {
		t.Fatalf("expected multi-account per platform to work: %v", err)
	}
	ig1, err := svc.CreateMock(ctx, su.Workspace.ID, CreateMockInput{Platform: "instagram", Username: "@kopikuy.ig", DisplayName: "KopiKuy IG"})
	if err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListActive(ctx, su.Workspace.ID)
	if err != nil || len(list) != 3 {
		t.Fatalf("expected 3 active accounts, got %d err=%v", len(list), err)
	}

	// Bind ig1 to a scheduled post -> SoftDisconnect must return 409 ACCOUNT_HAS_ACTIVE_SCHEDULES
	var postID string
	err = pool.QueryRow(ctx,
		`INSERT INTO posts (workspace_id, author_id, title, status, scheduled_at)
		 VALUES ($1, $2, 'Active Sched', 'scheduled', NOW() + INTERVAL '2 hour') RETURNING id`,
		su.Workspace.ID, su.User.ID,
	).Scan(&postID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO post_targets (post_id, workspace_id, social_account_id, status) VALUES ($1, $2, $3, 'scheduled')`,
		postID, su.Workspace.ID, ig1.ID,
	); err != nil {
		t.Fatal(err)
	}

	err = svc.SoftDisconnect(ctx, su.Workspace.ID, ig1.ID)
	var appErr *auth.AppError
	if !errors.As(err, &appErr) || appErr.Code != "ACCOUNT_HAS_ACTIVE_SCHEDULES" {
		t.Fatalf("expected ACCOUNT_HAS_ACTIVE_SCHEDULES, got %v", err)
	}

	// x2 has no active schedules -> SoftDisconnect succeeds and hides from ListActive
	if err := svc.SoftDisconnect(ctx, su.Workspace.ID, x2.ID); err != nil {
		t.Fatalf("SoftDisconnect x2 failed: %v", err)
	}
	list2, err := svc.ListActive(ctx, su.Workspace.ID)
	if err != nil || len(list2) != 2 {
		t.Fatalf("expected 2 active accounts after disconnect, got %d err=%v", len(list2), err)
	}
}

package accounts

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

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

func TestOAuthAccountPersistenceAndHealth(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping oauth accounts test")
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
		WorkspaceName: "OAuthLab",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@oauth.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := NewService(pool)
	svc.SetEncryptionKey([]byte("0123456789abcdef0123456789abcdef"))
	exp := time.Now().UTC().Add(14 * 24 * time.Hour)
	acc, err := svc.UpsertOAuthAccount(ctx, su.Workspace.ID, "instagram", UpsertOAuthInput{
		ExternalAccountID: "ig_user_99",
		Username:          "@oauth.ig",
		DisplayName:       "OAuth IG",
		AccessToken:       "ig-tok-1",
		RefreshToken:      "ig-ref-1",
		ExpiresAt:         &exp,
	})
	if err != nil || acc.IsMock || acc.HealthStatus != "active" {
		t.Fatalf("unexpected upsert result: %+v err=%v", acc, err)
	}

	toks, err := svc.GetWithTokens(ctx, su.Workspace.ID, acc.ID)
	if err != nil || toks.AccessToken != "ig-tok-1" || toks.RefreshToken != "ig-ref-1" {
		t.Fatalf("token roundtrip mismatch: %+v err=%v", toks, err)
	}

	if err := svc.SetHealth(ctx, su.Workspace.ID, acc.ID, "expiring_soon", "expiring"); err != nil {
		t.Fatal(err)
	}
	exp2 := time.Now().UTC().Add(60 * 24 * time.Hour)
	refreshed, err := svc.UpdateTokens(ctx, su.Workspace.ID, acc.ID, "ig-tok-2", "", &exp2)
	if err != nil || refreshed.HealthStatus != "active" || refreshed.LastError != nil {
		t.Fatalf("UpdateTokens failed: %+v err=%v", refreshed, err)
	}
	toks2, _ := svc.GetWithTokens(ctx, su.Workspace.ID, acc.ID)
	if toks2.AccessToken != "ig-tok-2" || toks2.RefreshToken != "ig-ref-1" {
		t.Fatalf("expected new access token + preserved refresh token, got %+v", toks2)
	}

	if err := svc.SoftDisconnect(ctx, su.Workspace.ID, acc.ID); err != nil {
		t.Fatal(err)
	}
	reconnected, err := svc.UpsertOAuthAccount(ctx, su.Workspace.ID, "instagram", UpsertOAuthInput{
		ExternalAccountID: "ig_user_99",
		Username:          "@oauth.ig.new",
		DisplayName:       "Reconnected IG",
		AccessToken:       "ig-tok-3",
	})
	if err != nil || reconnected.DisconnectedAt != nil || reconnected.ID != acc.ID {
		t.Fatalf("reconnect upsert failed: %+v err=%v", reconnected, err)
	}
}

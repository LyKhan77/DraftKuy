package auth

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping service integration test")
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
	return pool
}

func TestSetupLoginInviteAndPreferencesLifecycle(t *testing.T) {
	pool := openTestDB(t)
	svc := NewService(pool)
	ctx := context.Background()

	needs, err := svc.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("expected NeedsSetup true, got %v err=%v", needs, err)
	}

	ownerSess, ownerToken, err := svc.InitialSetup(ctx, SetupInput{
		WorkspaceName: "KopiKuy Studio",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@kopikuy.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatalf("InitialSetup failed: %v", err)
	}
	if ownerSess.User.Role != "owner" || ownerToken == "" {
		t.Fatalf("unexpected owner session: %+v", ownerSess)
	}

	// Second setup call must be locked
	_, _, err = svc.InitialSetup(ctx, SetupInput{
		WorkspaceName: "Evil",
		Name:          "Attacker",
		Email:         "evil@example.com",
		Password:      "StrongPass123",
	})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "SETUP_COMPLETED" {
		t.Fatalf("expected SETUP_COMPLETED, got %v", err)
	}

	// Create 48h single-use invite and accept as member
	inv, rawInvite, err := svc.CreateInvite(ctx, ownerSess.Workspace.ID, ownerSess.User.ID, CreateInviteInput{Email: "sinta@kopikuy.id"})
	if err != nil || inv.Role != "member" || rawInvite == "" {
		t.Fatalf("CreateInvite failed: %v", err)
	}

	memberSess, memberToken, err := svc.AcceptInvite(ctx, rawInvite, AcceptInviteInput{
		Name:     "Sinta",
		Email:    "sinta@kopikuy.id",
		Password: "MemberPass123",
	})
	if err != nil || memberSess.User.Role != "member" || memberToken == "" {
		t.Fatalf("AcceptInvite failed: %v", err)
	}

	// Reusing invite must fail
	if _, _, err := svc.AcceptInvite(ctx, rawInvite, AcceptInviteInput{
		Name:     "Dup",
		Email:    "dup@kopikuy.id",
		Password: "MemberPass123",
	}); err == nil {
		t.Fatalf("expected reused invite to fail")
	}

	// Update preferences
	en := "en"
	light := "light"
	updated, err := svc.UpdatePreferences(ctx, memberSess.User.ID, PreferencesInput{Locale: &en, Theme: &light})
	if err != nil || updated.Locale != "en" || updated.Theme != "light" {
		t.Fatalf("UpdatePreferences failed: %+v err=%v", updated, err)
	}

	// Authenticate + Logout
	if _, err := svc.Authenticate(ctx, memberToken); err != nil {
		t.Fatalf("Authenticate failed: %v", err)
	}
	if err := svc.Logout(ctx, memberToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.Authenticate(ctx, memberToken); err == nil {
		t.Fatalf("expected unauthenticated after logout")
	}

	// Encrypted Telegram & Discord webhook configuration + masking
	svc.SetEncryptionKey([]byte("0123456789abcdef0123456789abcdef"))
	tgTok := "123456:ABC-bot-token"
	tgChat := "-100999888"
	discURL := "https://discord.com/api/webhooks/123/secret"
	wsUpdated, err := svc.UpdateWorkspace(ctx, ownerSess.Workspace.ID, WorkspaceInput{
		TelegramBotToken:  &tgTok,
		TelegramChatID:    &tgChat,
		DiscordWebhookURL: &discURL,
	})
	if err != nil || !wsUpdated.HasTelegram || !wsUpdated.HasDiscord || wsUpdated.TelegramChatID == nil || *wsUpdated.TelegramChatID != tgChat {
		t.Fatalf("UpdateWorkspace webhook failed: %+v err=%v", wsUpdated, err)
	}
	wsCleared, err := svc.UpdateWorkspace(ctx, ownerSess.Workspace.ID, WorkspaceInput{ClearTelegram: true, ClearDiscord: true})
	if err != nil || wsCleared.HasTelegram || wsCleared.HasDiscord || wsCleared.TelegramChatID != nil {
		t.Fatalf("expected cleared webhooks: %+v err=%v", wsCleared, err)
	}
}

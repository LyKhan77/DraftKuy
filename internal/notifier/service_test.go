package notifier

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/db"
)

func TestNotifierInAppAndTelegramDiscordWebhooks(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping notifier integration test")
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
	encKey := []byte("0123456789abcdef0123456789abcdef")
	authSvc := auth.NewService(pool)
	authSvc.SetEncryptionKey(encKey)
	su, _, err := authSvc.InitialSetup(ctx, auth.SetupInput{
		WorkspaceName: "AlertLab",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@alertlab.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatal(err)
	}

	var tgCalls atomic.Int32
	var tgBody string
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := tgCalls.Add(1)
		b, _ := io.ReadAll(r.Body)
		tgBody = string(b)
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError) // verify retry on 5xx
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer tgSrv.Close()

	var discCalls atomic.Int32
	var discBody string
	discSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		discCalls.Add(1)
		b, _ := io.ReadAll(r.Body)
		discBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discSrv.Close()

	tgTok := "bot-secret-1"
	tgChat := "-10012345"
	// Store encrypted Telegram & Discord directly (Discord test server uses http locally, bypass https form check)
	tgEnc, _ := auth.Encrypt(encKey, []byte(tgTok))
	discEnc, _ := auth.Encrypt(encKey, []byte(discSrv.URL))
	if _, err := pool.Exec(ctx,
		`UPDATE workspaces SET telegram_bot_token_enc = $2, telegram_chat_id = $3, discord_webhook_url_enc = $4 WHERE id = $1`,
		su.Workspace.ID, tgEnc, tgChat, discEnc,
	); err != nil {
		t.Fatal(err)
	}

	svc := NewService(pool, encKey, "https://draftkuy.example.com")
	svc.SetTelegramAPIBase(tgSrv.URL)

	if err := svc.Notify(ctx, su.Workspace.ID, Event{
		Kind:         "publish_failed",
		TitleKey:     "notifPublishFailed",
		PostID:       "post-1",
		PostTitle:    "Promo Kopi",
		Platform:     "instagram",
		Username:     "@alertlab",
		ErrorCode:    "MOCK_REJECTED_CONTENT",
		ErrorMessage: "Rejected",
	}); err != nil {
		t.Fatalf("Notify failed: %v", err)
	}

	if tgCalls.Load() < 2 {
		t.Fatalf("expected Telegram webhook retry on 500 -> >=2 calls, got %d", tgCalls.Load())
	}
	if discCalls.Load() != 1 {
		t.Fatalf("expected Discord webhook 1 call, got %d", discCalls.Load())
	}

	var tgPayload map[string]any
	if err := json.Unmarshal([]byte(tgBody), &tgPayload); err != nil || tgPayload["chat_id"] != tgChat {
		t.Fatalf("unexpected telegram payload: %s", tgBody)
	}
	var discPayload map[string]any
	if err := json.Unmarshal([]byte(discBody), &discPayload); err != nil || discPayload["embeds"] == nil {
		t.Fatalf("unexpected discord payload: %s", discBody)
	}

	page, err := svc.List(ctx, su.Workspace.ID, 20, "")
	if err != nil || page.UnreadCount != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected List notifications: %+v err=%v", page, err)
	}
	if err := svc.MarkAllRead(ctx, su.Workspace.ID); err != nil {
		t.Fatal(err)
	}
	page2, err := svc.List(ctx, su.Workspace.ID, 20, "")
	if err != nil || page2.UnreadCount != 0 {
		t.Fatalf("expected unread 0 after MarkAllRead, got %+v err=%v", page2, err)
	}
}

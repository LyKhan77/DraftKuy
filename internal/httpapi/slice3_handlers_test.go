package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/publisher/mock"
	"github.com/draftkuy/draftkuy/internal/scheduler"
	"github.com/draftkuy/draftkuy/internal/storage"
)

func TestSlice3HTTPSchedulerPublishRetryNotificationsAndWebhook(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Slice 3 HTTP integration test")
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

	var tgHits atomic.Int32
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tgHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer tgSrv.Close()

	encKey := []byte("0123456789abcdef0123456789abcdef")
	cfg := config.Config{
		AppURL:        "http://localhost:8080",
		Port:          "8080",
		DatabaseURL:   dbURL,
		EncryptionKey: encKey,
		StorageDriver: "local",
		DataDir:       t.TempDir(),
		PublisherMode: "mock",
	}
	localStore, err := storage.NewLocal(cfg.DataDir, cfg.AppURL, encKey)
	if err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(pool)
	authSvc.SetEncryptionKey(encKey)
	mediaSvc := media.NewService(pool, localStore)
	acctSvc := accounts.NewService(pool)
	postSvc := posts.NewService(pool, mediaSvc)
	postSvc.SetPublisherMode("mock")
	notifSvc := notifier.NewService(pool, encKey, cfg.AppURL)
	notifSvc.SetTelegramAPIBase(tgSrv.URL)

	adapters := map[string]publisher.PublisherAdapter{
		"x":         mock.New("x"),
		"instagram": mock.New("instagram"),
		"tiktok":    mock.New("tiktok"),
	}
	worker := scheduler.NewWorker(pool, localStore, mediaSvc, notifSvc, encKey, adapters)

	h := NewServer(ServerDeps{
		Config:     cfg,
		Pool:       pool,
		AuthSvc:    authSvc,
		LocalStore: localStore,
		MediaSvc:   mediaSvc,
		AcctSvc:    acctSvc,
		PostSvc:    postSvc,
		NotifSvc:   notifSvc,
		Worker:     worker,
	})

	doReq := func(method, path string, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		var buf *bytes.Buffer
		if body != "" {
			buf = bytes.NewBufferString(body)
		} else {
			buf = &bytes.Buffer{}
		}
		req := httptest.NewRequest(method, path, buf)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Setup workspace & owner
	setupRec := doReq(http.MethodPost, "/api/v1/setup",
		`{"workspace_name":"Studio3","timezone":"Asia/Jakarta","locale":"id","name":"Raka","email":"raka@s3.id","password":"StrongPass123"}`, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	cookie := setupRec.Result().Cookies()[0]

	// 2. Reject non-HTTPS Discord URL and configure saved Telegram webhook via PATCH /api/v1/workspace
	badDiscordRec := doReq(http.MethodPatch, "/api/v1/workspace", `{"discord_webhook_url":"http://insecure.local/hook"}`, cookie)
	if badDiscordRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for non-HTTPS discord webhook, got %d", badDiscordRec.Code)
	}
	wsPatchPayload, _ := json.Marshal(map[string]any{
		"telegram_bot_token": "bot-s3-token",
		"telegram_chat_id":   "-10098765",
	})
	wsPatchRec := doReq(http.MethodPatch, "/api/v1/workspace", string(wsPatchPayload), cookie)
	if wsPatchRec.Code != http.StatusOK {
		t.Fatalf("workspace webhook patch failed: %d %s", wsPatchRec.Code, wsPatchRec.Body.String())
	}
	testHookRec := doReq(http.MethodPost, "/api/v1/workspace/test-webhook", "", cookie)
	if testHookRec.Code != http.StatusOK {
		t.Fatalf("test-webhook failed: %d %s", testHookRec.Code, testHookRec.Body.String())
	}
	var hookRes notifier.WebhookTestResult
	if err := json.Unmarshal(testHookRec.Body.Bytes(), &hookRes); err != nil || !hookRes.TelegramOK {
		t.Fatalf("expected telegram_ok=true, got %+v (%s)", hookRes, testHookRec.Body.String())
	}

	// 3. Create mock X + IG accounts
	xRec := doReq(http.MethodPost, "/api/v1/accounts/mock", `{"platform":"x","username":"@s3_x","display_name":"S3 X"}`, cookie)
	igRec := doReq(http.MethodPost, "/api/v1/accounts/mock", `{"platform":"instagram","username":"@s3.ig","display_name":"S3 IG"}`, cookie)
	if xRec.Code != http.StatusCreated || igRec.Code != http.StatusCreated {
		t.Fatalf("mock accounts failed: x=%d ig=%d", xRec.Code, igRec.Code)
	}
	var xAcc, igAcc accounts.SocialAccount
	_ = json.Unmarshal(xRec.Body.Bytes(), &xAcc)
	_ = json.Unmarshal(igRec.Body.Bytes(), &igAcc)

	// 4. Upload PNG asset
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "hero.png")
	_ = png.Encode(fw, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	_ = mw.WriteField("purpose", "library")
	_ = mw.Close()
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.AddCookie(cookie)
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var asset media.MediaAsset
	_ = json.Unmarshal(upRec.Body.Bytes(), &asset)

	// 5. Create post with permanent error trigger on IG override
	createBody, _ := json.Marshal(map[string]any{
		"title":        "Launch HTTP",
		"base_caption": "Good base caption",
		"media_ids":    []string{asset.ID},
		"targets": []map[string]any{
			{"social_account_id": xAcc.ID},
			{"social_account_id": igAcc.ID, "caption_override": "[MOCK_PERMANENT] Reject"},
		},
	})
	createRec := doReq(http.MethodPost, "/api/v1/posts", string(createBody), cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create post failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created posts.Post
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	// 6. Publish now with empty body + run worker once -> partial_failed & unread notification
	pubRec := doReq(http.MethodPost, "/api/v1/posts/"+created.ID+"/publish-now", "", cookie)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish-now failed: %d %s", pubRec.Code, pubRec.Body.String())
	}
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}

	getMidRec := doReq(http.MethodGet, "/api/v1/posts/"+created.ID, "", cookie)
	var midPost posts.Post
	_ = json.Unmarshal(getMidRec.Body.Bytes(), &midPost)
	if midPost.Status != "partial_failed" {
		t.Fatalf("expected partial_failed, got %s (%s)", midPost.Status, getMidRec.Body.String())
	}

	// 7. Check notifications (unread >= 1) and mark all read
	notifRec := doReq(http.MethodGet, "/api/v1/notifications", "", cookie)
	if notifRec.Code != http.StatusOK {
		t.Fatalf("list notifications failed: %d %s", notifRec.Code, notifRec.Body.String())
	}
	var notifPage notifier.NotificationPage
	_ = json.Unmarshal(notifRec.Body.Bytes(), &notifPage)
	if notifPage.UnreadCount == 0 || len(notifPage.Items) == 0 || notifPage.Items[0].Kind != "publish_failed" {
		t.Fatalf("expected unread publish_failed notification, got %+v", notifPage)
	}
	readAllRec := doReq(http.MethodPost, "/api/v1/notifications/read-all", "", cookie)
	if readAllRec.Code != http.StatusOK {
		t.Fatalf("read-all failed: %d %s", readAllRec.Code, readAllRec.Body.String())
	}
	notifAfterRec := doReq(http.MethodGet, "/api/v1/notifications", "", cookie)
	var notifAfter notifier.NotificationPage
	_ = json.Unmarshal(notifAfterRec.Body.Bytes(), &notifAfter)
	if notifAfter.UnreadCount != 0 {
		t.Fatalf("expected unread_count=0 after read-all, got %d", notifAfter.UnreadCount)
	}

	// 8. Patch failed IG override & retry -> posted
	patchIG, _ := json.Marshal(map[string]any{
		"patch_targets_only": true,
		"targets": []map[string]any{
			{"social_account_id": igAcc.ID, "caption_override": "Fixed IG caption"},
		},
	})
	patchRec := doReq(http.MethodPatch, "/api/v1/posts/"+created.ID, string(patchIG), cookie)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch failed target override failed: %d %s", patchRec.Code, patchRec.Body.String())
	}
	retryRec := doReq(http.MethodPost, "/api/v1/posts/"+created.ID+"/retry", "", cookie)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("retry failed: %d %s", retryRec.Code, retryRec.Body.String())
	}
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	finalRec := doReq(http.MethodGet, "/api/v1/posts/"+created.ID, "", cookie)
	var finalPost posts.Post
	_ = json.Unmarshal(finalRec.Body.Bytes(), &finalPost)
	if finalPost.Status != "posted" {
		t.Fatalf("expected posted after retry, got %s", finalPost.Status)
	}

	// 9. Schedule and unschedule a second post
	secondBody, _ := json.Marshal(map[string]any{
		"title":        "Sched Toggle",
		"base_caption": "Scheduled copy",
		"targets":      []map[string]any{{"social_account_id": xAcc.ID}},
	})
	secondRec := doReq(http.MethodPost, "/api/v1/posts", string(secondBody), cookie)
	var second posts.Post
	_ = json.Unmarshal(secondRec.Body.Bytes(), &second)

	schedPayload, _ := json.Marshal(map[string]any{
		"scheduled_at":        time.Now().UTC().Add(4 * time.Hour),
		"expected_updated_at": second.UpdatedAt,
	})
	schedRec := doReq(http.MethodPost, "/api/v1/posts/"+second.ID+"/schedule", string(schedPayload), cookie)
	if schedRec.Code != http.StatusOK {
		t.Fatalf("schedule failed: %d %s", schedRec.Code, schedRec.Body.String())
	}
	unschedRec := doReq(http.MethodPost, "/api/v1/posts/"+second.ID+"/unschedule", "", cookie)
	if unschedRec.Code != http.StatusOK {
		t.Fatalf("unschedule failed: %d %s", unschedRec.Code, unschedRec.Body.String())
	}
	var unschedPost posts.Post
	_ = json.Unmarshal(unschedRec.Body.Bytes(), &unschedPost)
	if unschedPost.Status != "ready" {
		t.Fatalf("expected ready after unschedule, got %s", unschedPost.Status)
	}

	// At least test-webhook + permanent publish_failed notification reached tgSrv
	if tgHits.Load() < 2 {
		t.Fatalf("expected >= 2 Telegram webhook calls, got %d", tgHits.Load())
	}
}

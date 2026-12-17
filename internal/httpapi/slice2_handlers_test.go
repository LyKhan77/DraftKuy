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
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/storage"
)

func TestSlice2HTTPMediaAccountsAndPostsFlow(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Slice 2 HTTP integration test")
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

	cfg := config.Config{
		AppURL:        "http://localhost:8080",
		Port:          "8080",
		DatabaseURL:   dbURL,
		EncryptionKey: []byte("0123456789abcdef0123456789abcdef"),
		StorageDriver: "local",
		DataDir:       t.TempDir(),
		PublisherMode: "mock",
	}
	localStore, err := storage.NewLocal(cfg.DataDir, cfg.AppURL, cfg.EncryptionKey)
	if err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(pool)
	mediaSvc := media.NewService(pool, localStore)
	acctSvc := accounts.NewService(pool)
	postSvc := posts.NewService(pool, mediaSvc)

	h := NewServer(ServerDeps{
		Config:     cfg,
		Pool:       pool,
		AuthSvc:    authSvc,
		LocalStore: localStore,
		MediaSvc:   mediaSvc,
		AcctSvc:    acctSvc,
		PostSvc:    postSvc,
	})

	// 1. Setup Owner
	setupRec := httptest.NewRecorder()
	h.ServeHTTP(setupRec, httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(
		`{"workspace_name":"Studio2","timezone":"Asia/Jakarta","locale":"id","name":"Raka","email":"raka@s2.id","password":"StrongPass123"}`,
	)))
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	cookie := setupRec.Result().Cookies()[0]

	// 2. Create mock social accounts
	accReq := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/mock", bytes.NewBufferString(`{"platform":"x","username":"@studio2_x","display_name":"Studio2 X"}`))
	accReq.AddCookie(cookie)
	accRec := httptest.NewRecorder()
	h.ServeHTTP(accRec, accReq)
	if accRec.Code != http.StatusCreated {
		t.Fatalf("create mock account failed: %d %s", accRec.Code, accRec.Body.String())
	}
	var xAcc accounts.SocialAccount
	if err := json.Unmarshal(accRec.Body.Bytes(), &xAcc); err != nil {
		t.Fatal(err)
	}

	// 3. Multipart upload PNG -> verify signed GET /media/files/... and Range 206
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	var mpBody bytes.Buffer
	mw := multipart.NewWriter(&mpBody)
	_ = mw.WriteField("purpose", "library")
	fw, _ := mw.CreateFormFile("file", "hero.png")
	_, _ = fw.Write(pngBuf.Bytes())
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &mpBody)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.AddCookie(cookie)
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var asset media.MediaAsset
	if err := json.Unmarshal(upRec.Body.Bytes(), &asset); err != nil {
		t.Fatal(err)
	}

	u, _ := url.Parse(asset.PreviewURL)
	fileRec := httptest.NewRecorder()
	h.ServeHTTP(fileRec, httptest.NewRequest(http.MethodGet, u.RequestURI(), nil))
	if fileRec.Code != http.StatusOK || fileRec.Body.Len() != pngBuf.Len() {
		t.Fatalf("expected 200 full PNG, got %d len=%d", fileRec.Code, fileRec.Body.Len())
	}

	rangeReq := httptest.NewRequest(http.MethodGet, u.RequestURI(), nil)
	rangeReq.Header.Set("Range", "bytes=0-3")
	rangeRec := httptest.NewRecorder()
	h.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent || rangeRec.Body.Len() != 4 {
		t.Fatalf("expected 206 partial content len=4, got %d len=%d", rangeRec.Code, rangeRec.Body.Len())
	}

	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, u.Path+"?exp=9999999999&sig=deadbeef", nil))
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 tampered signed URL, got %d", badRec.Code)
	}

	// 4. Create Post, trigger 409 POST_CONFLICT, update, duplicate
	createBody := `{"title":"Post 1","base_caption":"Hello DraftKuy","media_ids":["` + asset.ID + `"],"targets":[{"social_account_id":"` + xAcc.ID + `"}]}`
	pReq := httptest.NewRequest(http.MethodPost, "/api/v1/posts", bytes.NewBufferString(createBody))
	pReq.AddCookie(cookie)
	pRec := httptest.NewRecorder()
	h.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("create post failed: %d %s", pRec.Code, pRec.Body.String())
	}
	var created posts.Post
	if err := json.Unmarshal(pRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// Conflict with stale timestamp
	patchConflict := httptest.NewRequest(http.MethodPatch, "/api/v1/posts/"+created.ID, bytes.NewBufferString(`{"expected_updated_at":"2020-01-01T00:00:00Z","title":"New"}`))
	patchConflict.AddCookie(cookie)
	confRec := httptest.NewRecorder()
	h.ServeHTTP(confRec, patchConflict)
	if confRec.Code != http.StatusConflict || !strings.Contains(confRec.Body.String(), "POST_CONFLICT") {
		t.Fatalf("expected 409 POST_CONFLICT, got %d %s", confRec.Code, confRec.Body.String())
	}

	// Duplicate post
	dupReq := httptest.NewRequest(http.MethodPost, "/api/v1/posts/"+created.ID+"/duplicate", nil)
	dupReq.AddCookie(cookie)
	dupRec := httptest.NewRecorder()
	h.ServeHTTP(dupRec, dupReq)
	if dupRec.Code != http.StatusCreated {
		t.Fatalf("duplicate failed: %d %s", dupRec.Code, dupRec.Body.String())
	}

	// 5. Lock post as scheduled -> Delete media 409 MEDIA_IN_USE & Disconnect account 409 ACCOUNT_HAS_ACTIVE_SCHEDULES
	if _, err := pool.Exec(ctx, `UPDATE posts SET status = 'scheduled', scheduled_at = NOW() + INTERVAL '1 hour' WHERE id = $1`, created.ID); err != nil {
		t.Fatal(err)
	}
	delMedReq := httptest.NewRequest(http.MethodDelete, "/api/v1/media/"+asset.ID, nil)
	delMedReq.AddCookie(cookie)
	delMedRec := httptest.NewRecorder()
	h.ServeHTTP(delMedRec, delMedReq)
	if delMedRec.Code != http.StatusConflict || !strings.Contains(delMedRec.Body.String(), "MEDIA_IN_USE") {
		t.Fatalf("expected 409 MEDIA_IN_USE, got %d %s", delMedRec.Code, delMedRec.Body.String())
	}

	delAccReq := httptest.NewRequest(http.MethodDelete, "/api/v1/accounts/"+xAcc.ID, nil)
	delAccReq.AddCookie(cookie)
	delAccRec := httptest.NewRecorder()
	h.ServeHTTP(delAccRec, delAccReq)
	if delAccRec.Code != http.StatusConflict || !strings.Contains(delAccRec.Body.String(), "ACCOUNT_HAS_ACTIVE_SCHEDULES") {
		t.Fatalf("expected 409 ACCOUNT_HAS_ACTIVE_SCHEDULES, got %d %s", delAccRec.Code, delAccRec.Body.String())
	}
}

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestSlice5WorkspaceExportAndSecurityHardening(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Slice 5 integration test")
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
	cfg := config.Config{
		AppURL:        "http://localhost:8080",
		Port:          "8080",
		DatabaseURL:   dbURL,
		EncryptionKey: encKey,
		StorageDriver: "local",
		DataDir:       t.TempDir(),
		PublisherMode: "mock",
	}
	localStore, _ := storage.NewLocal(cfg.DataDir, cfg.AppURL, encKey)
	authSvc := auth.NewService(pool)
	authSvc.SetEncryptionKey(encKey)
	mediaSvc := media.NewService(pool, localStore)
	acctSvc := accounts.NewService(pool)
	acctSvc.SetEncryptionKey(encKey)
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

	doReq := func(method, path, body string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Setup Owner + Webhook + OAuth Secret Token + Member + Post
	setupRec := doReq(http.MethodPost, "/api/v1/setup",
		`{"workspace_name":"ExportStudio","timezone":"Asia/Jakarta","locale":"id","name":"Raka","email":"raka@exp.id","password":"StrongPass123"}`, nil, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d", setupRec.Code)
	}
	ownerCookie := setupRec.Result().Cookies()[0]

	var meResp struct {
		Workspace auth.Workspace `json:"workspace"`
		User      auth.User      `json:"user"`
	}
	_ = json.Unmarshal(doReq(http.MethodGet, "/api/v1/me", "", ownerCookie, nil).Body.Bytes(), &meResp)

	_ = doReq(http.MethodPatch, "/api/v1/workspace", `{"discord_webhook_url":"https://discord.com/api/webhooks/secret_webhook_123"}`, ownerCookie, nil)
	acc, err := acctSvc.UpsertOAuthAccount(ctx, meResp.Workspace.ID, "x", accounts.UpsertOAuthInput{
		ExternalAccountID: "x_exp_1",
		Username:          "@export_x",
		DisplayName:       "Export X",
		AccessToken:       "secret_access_token_xyz",
		RefreshToken:      "secret_refresh_token_xyz",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = postSvc.Create(ctx, meResp.Workspace.ID, meResp.User.ID, posts.CreateInput{
		Title:       "Backup Check",
		BaseCaption: "Exportable post content",
		Targets:     []posts.TargetInput{{SocialAccountID: acc.ID}},
	})

	invRec := doReq(http.MethodPost, "/api/v1/team/invites", `{"email":"member@exp.id"}`, ownerCookie, nil)
	var invResp struct {
		InviteURL string `json:"invite_url"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &invResp)
	parts := strings.Split(invResp.InviteURL, "/invite/")
	accInvRec := doReq(http.MethodPost, "/api/v1/invites/"+parts[1]+"/accept", `{"name":"Mina","email":"member@exp.id","password":"StrongPass123"}`, nil, nil)
	memberCookie := accInvRec.Result().Cookies()[0]

	// 1. Member denied export (403)
	memExpRec := doReq(http.MethodGet, "/api/v1/workspace/export", "", memberCookie, nil)
	if memExpRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member export, got %d", memExpRec.Code)
	}

	// 2. Owner export -> 200, attachment header, contains post, ZERO leaked secrets
	expRec := doReq(http.MethodGet, "/api/v1/workspace/export", "", ownerCookie, nil)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", expRec.Code, expRec.Body.String())
	}
	if !strings.Contains(expRec.Header().Get("Content-Disposition"), "draftkuy-export-") {
		t.Fatalf("missing Content-Disposition filename, got %q", expRec.Header().Get("Content-Disposition"))
	}
	rawExport := expRec.Body.String()
	for _, forbidden := range []string{"password_hash", "argon2id", "secret_access_token_xyz", "secret_refresh_token_xyz", "secret_webhook_123"} {
		if strings.Contains(rawExport, forbidden) {
			t.Fatalf("export leaked secret marker %q!", forbidden)
		}
	}
	var parsed map[string]any
	if err := json.Unmarshal(expRec.Body.Bytes(), &parsed); err != nil || int(parsed["schema_version"].(float64)) != 1 {
		t.Fatalf("invalid export JSON: %v", err)
	}

	// 3. Security headers + JSON 404/405 + CSRF protection
	if expRec.Header().Get("Content-Security-Policy") == "" || expRec.Header().Get("X-Frame-Options") != "DENY" || expRec.Header().Get("Permissions-Policy") == "" {
		t.Fatalf("missing hardened security headers: %+v", expRec.Header())
	}
	notFoundRec := doReq(http.MethodGet, "/api/v1/does-not-exist", "", ownerCookie, nil)
	if notFoundRec.Code != http.StatusNotFound || !strings.Contains(notFoundRec.Body.String(), "NOT_FOUND") {
		t.Fatalf("expected JSON 404 NOT_FOUND on unknown /api/* route, got %d %s", notFoundRec.Code, notFoundRec.Body.String())
	}
	methodRec := doReq(http.MethodDelete, "/api/v1/me", "", ownerCookie, nil)
	if methodRec.Code != http.StatusMethodNotAllowed || !strings.Contains(methodRec.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatalf("expected JSON 405 METHOD_NOT_ALLOWED on /api/v1/me DELETE, got %d %s", methodRec.Code, methodRec.Body.String())
	}
	csrfRec := doReq(http.MethodPost, "/api/v1/posts", `{"title":"x"}`, ownerCookie, map[string]string{"Origin": "https://evil.example"})
	if csrfRec.Code != http.StatusForbidden || !strings.Contains(csrfRec.Body.String(), "CSRF_ORIGIN_MISMATCH") {
		t.Fatalf("expected 403 CSRF_ORIGIN_MISMATCH, got %d %s", csrfRec.Code, csrfRec.Body.String())
	}
}

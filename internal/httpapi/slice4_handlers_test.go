package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/draftkuy/draftkuy/internal/oauth"
	"github.com/draftkuy/draftkuy/internal/publisher"
	xpub "github.com/draftkuy/draftkuy/internal/publisher/x"
)

func TestSlice4HTTPOAuthFlowAndTokenRefresh(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Slice 4 HTTP integration test")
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

	xSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/2/oauth2/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "refresh_token" {
				_, _ = w.Write([]byte(`{"access_token":"x-live-acc-2","refresh_token":"x-live-ref-2","expires_in":7200}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"x-live-acc-1","refresh_token":"x-live-ref-1","expires_in":7200}`))
		case r.Method == http.MethodGet && r.URL.Path == "/2/users/me":
			_, _ = w.Write([]byte(`{"data":{"id":"x_live_99","username":"draftkuy_live","name":"DraftKuy Live"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer xSrv.Close()

	encKey := []byte("0123456789abcdef0123456789abcdef")
	cfg := config.Config{
		AppURL:        "http://localhost:8080",
		Port:          "8080",
		DatabaseURL:   dbURL,
		EncryptionKey: encKey,
		PublisherMode: "live",
	}
	authSvc := auth.NewService(pool)
	authSvc.SetEncryptionKey(encKey)
	acctSvc := accounts.NewService(pool)
	acctSvc.SetEncryptionKey(encKey)

	h := NewServer(ServerDeps{
		Config:          cfg,
		Pool:            pool,
		AuthSvc:         authSvc,
		AcctSvc:         acctSvc,
		Adapters:        map[string]publisher.PublisherAdapter{"x": xpub.New(xpub.Config{ClientID: "cid", ClientSecret: "csec", APIBaseURL: xSrv.URL})},
		OAuthConfigured: map[string]bool{"x": true},
	})

	setupRec := httptest.NewRecorder()
	h.ServeHTTP(setupRec, httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(
		`{"workspace_name":"Studio4","timezone":"Asia/Jakarta","locale":"id","name":"Raka","email":"raka@s4.id","password":"StrongPass123"}`,
	)))
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	sessCookie := setupRec.Result().Cookies()[0]

	// 1. Start OAuth flow -> 302 redirect + signed state cookie
	startReq := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/x/start", nil)
	startReq.AddCookie(sessCookie)
	startRec := httptest.NewRecorder()
	h.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect on start, got %d %s", startRec.Code, startRec.Body.String())
	}
	loc, err := url.Parse(startRec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	stateParam := loc.Query().Get("state")
	var stateCookie *http.Cookie
	for _, c := range startRec.Result().Cookies() {
		if c.Name == oauth.StateCookieName {
			stateCookie = c
		}
	}
	if stateCookie == nil || stateParam == "" {
		t.Fatalf("missing state cookie or state query parameter")
	}

	// 2. Callback with tampered state rejected (400 OAUTH_STATE_INVALID)
	badCbReq := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/x/callback?code=c1&state=wrong", nil)
	badCbReq.AddCookie(sessCookie)
	badCbReq.AddCookie(stateCookie)
	badCbRec := httptest.NewRecorder()
	h.ServeHTTP(badCbRec, badCbReq)
	if badCbRec.Code != http.StatusBadRequest || !strings.Contains(badCbRec.Body.String(), "OAUTH_STATE_INVALID") {
		t.Fatalf("expected OAUTH_STATE_INVALID, got %d %s", badCbRec.Code, badCbRec.Body.String())
	}

	// 3. Valid callback redirects to /settings?oauth_connected=x & persists account
	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/oauth/x/callback?code=authcode1&state="+url.QueryEscape(stateParam), nil)
	cbReq.AddCookie(sessCookie)
	cbReq.AddCookie(stateCookie)
	cbRec := httptest.NewRecorder()
	h.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "http://localhost:8080/settings?oauth_connected=x" {
		t.Fatalf("expected redirect to /settings?oauth_connected=x, got %d %s (%s)", cbRec.Code, cbRec.Header().Get("Location"), cbRec.Body.String())
	}

	// 4. List accounts & refresh token
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
	listReq.AddCookie(sessCookie)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	var listResp struct {
		Items []accounts.SocialAccount `json:"items"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if len(listResp.Items) != 1 || listResp.Items[0].IsMock || listResp.Items[0].Username != "@draftkuy_live" {
		t.Fatalf("unexpected accounts after OAuth callback: %+v", listResp.Items)
	}

	refReq := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/"+listResp.Items[0].ID+"/refresh", nil)
	refReq.AddCookie(sessCookie)
	refRec := httptest.NewRecorder()
	h.ServeHTTP(refRec, refReq)
	if refRec.Code != http.StatusOK {
		t.Fatalf("refresh failed: %d %s", refRec.Code, refRec.Body.String())
	}
	toks, err := acctSvc.GetWithTokens(ctx, listResp.Items[0].WorkspaceID, listResp.Items[0].ID)
	if err != nil || toks.AccessToken != "x-live-acc-2" || toks.RefreshToken != "x-live-ref-2" {
		t.Fatalf("expected refreshed tokens persisted, got %+v err=%v", toks, err)
	}
}

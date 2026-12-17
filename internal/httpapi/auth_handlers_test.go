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

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/db"
)

func TestHTTPSetupAuthAndRBACFlow(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping HTTP integration test")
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
		StorageDriver: "local",
		PublisherMode: "mock",
	}
	h := NewServer(ServerDeps{
		Config:  cfg,
		Pool:    pool,
		AuthSvc: auth.NewService(pool),
	})

	// 0. Healthz returns ok: true, db: ok
	hzRec := httptest.NewRecorder()
	h.ServeHTTP(hzRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if hzRec.Code != http.StatusOK || !strings.Contains(hzRec.Body.String(), `"ok":true`) || !strings.Contains(hzRec.Body.String(), `"db":"ok"`) {
		t.Fatalf("unexpected healthz: %d %s", hzRec.Code, hzRec.Body.String())
	}

	// 1. Setup status is true
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"needs_setup":true`) {
		t.Fatalf("unexpected setup status: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Complete /setup as Owner
	body := `{"workspace_name":"KopiKuy","timezone":"Asia/Jakarta","locale":"id","name":"Raka","email":"raka@kopikuy.id","password":"StrongPass123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 setup, got %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie on setup")
	}
	ownerCookie := cookies[0]

	// 2b. /api/v1/me returns publisher_mode and storage_driver
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meReq.AddCookie(ownerCookie)
	meRec := httptest.NewRecorder()
	h.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), `"publisher_mode":"mock"`) || !strings.Contains(meRec.Body.String(), `"storage_driver":"local"`) {
		t.Fatalf("unexpected /me response: %d %s", meRec.Code, meRec.Body.String())
	}

	// 3. Owner creates invite
	invReq := httptest.NewRequest(http.MethodPost, "/api/v1/team/invites", bytes.NewBufferString(`{"email":"member@kopikuy.id"}`))
	invReq.AddCookie(ownerCookie)
	invRec := httptest.NewRecorder()
	h.ServeHTTP(invRec, invReq)
	if invRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 invite, got %d %s", invRec.Code, invRec.Body.String())
	}
	var invResp struct {
		InviteURL string `json:"invite_url"`
	}
	if err := json.Unmarshal(invRec.Body.Bytes(), &invResp); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(invResp.InviteURL, "/invite/")
	token := parts[len(parts)-1]

	// 4. Member accepts invite
	accBody := `{"name":"Mila","email":"member@kopikuy.id","password":"MemberPass123"}`
	accRec := httptest.NewRecorder()
	h.ServeHTTP(accRec, httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/accept", bytes.NewBufferString(accBody)))
	if accRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 accept invite, got %d %s", accRec.Code, accRec.Body.String())
	}
	memberCookie := accRec.Result().Cookies()[0]

	// 5. Member calling Owner-only /api/v1/team must get 403
	teamReq := httptest.NewRequest(http.MethodGet, "/api/v1/team", nil)
	teamReq.AddCookie(memberCookie)
	teamRec := httptest.NewRecorder()
	h.ServeHTTP(teamRec, teamReq)
	if teamRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member on /team, got %d", teamRec.Code)
	}
}

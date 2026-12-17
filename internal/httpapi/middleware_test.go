package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func TestCSRFOriginCheck(t *testing.T) {
	okHandler := CSRFOriginCheck("http://localhost:8080")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	// Cross-origin POST must fail 403
	req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", rec.Code)
	}

	// Same-origin POST must pass
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/posts", nil)
	req2.Header.Set("Origin", "http://localhost:8080")
	rec2 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for same-origin POST, got %d", rec2.Code)
	}

	// GET without Origin must pass
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	rec3 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for GET, got %d", rec3.Code)
	}
}

func TestLoginRateLimiter(t *testing.T) {
	rl := NewLoginRateLimiter(10, 15*time.Minute)
	key := "1.2.3.4|user@example.com"
	for i := 0; i < 10; i++ {
		if !rl.Allow(key) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		rl.RecordFailure(key)
	}
	if rl.Allow(key) {
		t.Fatalf("11th attempt must be rate limited")
	}
	rl.Reset(key)
	if !rl.Allow(key) {
		t.Fatalf("reset must clear limiter")
	}
}

func TestRequireOwner(t *testing.T) {
	h := RequireOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/team/invites", nil)
	ctx := withSessionUser(req.Context(), &auth.SessionUser{User: auth.User{ID: "u1", Role: "member"}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/team/invites", nil)
	ctx2 := withSessionUser(req2.Context(), &auth.SessionUser{User: auth.User{ID: "u2", Role: "owner"}})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2.WithContext(ctx2))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner, got %d", rec2.Code)
	}
}

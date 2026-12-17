package httpapi

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/scheduler"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	svc             *auth.Service
	pool            *pgxpool.Pool
	appURL          string
	cookieSecure    bool
	publisherMode   string
	storageDriver   string
	limiter         *LoginRateLimiter
	localStore      *storage.LocalProvider
	mediaSvc        *media.Service
	acctSvc         *accounts.Service
	postSvc         *posts.Service
	notifSvc        *notifier.Service
	worker          *scheduler.Worker
	encKey          []byte
	adapters        map[string]publisher.PublisherAdapter
	oauthConfigured map[string]bool
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	if err := h.pool.Ping(r.Context()); err != nil {
		WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "db": "error"})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "db": "ok"})
}

func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := h.svc.NeedsSetup(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"needs_setup": needs})
}

func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	var in auth.SetupInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	su, rawToken, err := h.svc.InitialSetup(r.Context(), in)
	if err != nil {
		WriteError(w, err)
		return
	}
	h.setSessionCookie(w, rawToken)
	WriteJSON(w, http.StatusCreated, su)
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in auth.LoginInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	key := clientIP(r) + "|" + strings.ToLower(strings.TrimSpace(in.Email))
	if !h.limiter.Allow(key) {
		WriteError(w, auth.NewError(http.StatusTooManyRequests, "RATE_LIMITED", "Too many failed login attempts; try again later", nil))
		return
	}
	su, rawToken, err := h.svc.Login(r.Context(), in)
	if err != nil {
		h.limiter.RecordFailure(key)
		WriteError(w, err)
		return
	}
	h.limiter.Reset(key)
	h.setSessionCookie(w, rawToken)
	WriteJSON(w, http.StatusOK, su)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		_ = h.svc.Logout(r.Context(), c.Value)
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	providers := map[string]bool{"x": false, "instagram": false, "tiktok": false}
	for k, v := range h.oauthConfigured {
		providers[k] = v
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"user":            su.User,
		"workspace":       su.Workspace,
		"publisher_mode":  h.publisherMode,
		"storage_driver":  h.storageDriver,
		"oauth_providers": providers,
	})
}

func (h *Handler) UpdatePreferences(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in auth.PreferencesInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	user, err := h.svc.UpdatePreferences(r.Context(), su.User.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	ws, err := h.svc.GetWorkspace(r.Context(), su.Workspace.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

func (h *Handler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in auth.WorkspaceInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	ws, err := h.svc.UpdateWorkspace(r.Context(), su.Workspace.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"workspace": ws, "updated_at": time.Now().UTC()})
}

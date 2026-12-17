package httpapi

import (
	"io/fs"
	"net/http"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/web"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewServer(cfg config.Config, pool *pgxpool.Pool, svc *auth.Service, spaFS fs.FS) http.Handler {
	h := &Handler{
		svc:           svc,
		pool:          pool,
		appURL:        cfg.AppURL,
		cookieSecure:  cfg.CookieSecure,
		publisherMode: cfg.PublisherMode,
		storageDriver: cfg.StorageDriver,
		limiter:       NewLoginRateLimiter(10, 15*time.Minute),
	}

	mux := http.NewServeMux()
	authMW := AuthMiddleware(svc)
	ownerOnly := func(fn http.HandlerFunc) http.Handler {
		return authMW(RequireOwner(fn))
	}

	mux.HandleFunc("GET /healthz", h.Healthz)
	mux.HandleFunc("GET /api/v1/setup/status", h.SetupStatus)
	mux.HandleFunc("POST /api/v1/setup", h.Setup)
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", h.Logout)
	mux.HandleFunc("POST /api/v1/invites/{token}/accept", h.AcceptInvite)

	mux.Handle("GET /api/v1/me", authMW(http.HandlerFunc(h.Me)))
	mux.Handle("PATCH /api/v1/me/preferences", authMW(http.HandlerFunc(h.UpdatePreferences)))
	mux.Handle("GET /api/v1/workspace", authMW(http.HandlerFunc(h.GetWorkspace)))
	mux.Handle("PATCH /api/v1/workspace", ownerOnly(h.UpdateWorkspace))

	mux.Handle("GET /api/v1/team", ownerOnly(h.ListTeam))
	mux.Handle("POST /api/v1/team/invites", ownerOnly(h.CreateInvite))
	mux.Handle("DELETE /api/v1/team/invites/{id}", ownerOnly(h.RevokeInvite))
	mux.Handle("PATCH /api/v1/team/members/{id}", ownerOnly(h.UpdateMember))

	if spaFS != nil {
		mux.Handle("/", web.SPAHandler(spaFS))
	}

	return SecurityHeaders(CSRFOriginCheck(cfg.AppURL)(mux))
}

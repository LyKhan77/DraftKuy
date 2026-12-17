package httpapi

import (
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/scheduler"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/draftkuy/draftkuy/web"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ServerDeps struct {
	Config          config.Config
	Pool            *pgxpool.Pool
	AuthSvc         *auth.Service
	LocalStore      *storage.LocalProvider
	MediaSvc        *media.Service
	AcctSvc         *accounts.Service
	PostSvc         *posts.Service
	NotifSvc        *notifier.Service
	Worker          *scheduler.Worker
	Adapters        map[string]publisher.PublisherAdapter
	OAuthConfigured map[string]bool
	SPAFS           fs.FS
}

func NewServer(deps ServerDeps) http.Handler {
	cfg := deps.Config
	h := &Handler{
		svc:             deps.AuthSvc,
		pool:            deps.Pool,
		appURL:          cfg.AppURL,
		cookieSecure:    cfg.CookieSecure,
		publisherMode:   cfg.PublisherMode,
		storageDriver:   cfg.StorageDriver,
		limiter:         NewLoginRateLimiter(10, 15*time.Minute),
		localStore:      deps.LocalStore,
		mediaSvc:        deps.MediaSvc,
		acctSvc:         deps.AcctSvc,
		postSvc:         deps.PostSvc,
		notifSvc:        deps.NotifSvc,
		worker:          deps.Worker,
		encKey:          cfg.EncryptionKey,
		adapters:        deps.Adapters,
		oauthConfigured: deps.OAuthConfigured,
	}

	mux := http.NewServeMux()
	authMW := AuthMiddleware(deps.AuthSvc)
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
	mux.Handle("GET /api/v1/workspace/export", ownerOnly(h.ExportWorkspace))

	mux.Handle("GET /api/v1/team", ownerOnly(h.ListTeam))
	mux.Handle("POST /api/v1/team/invites", ownerOnly(h.CreateInvite))
	mux.Handle("DELETE /api/v1/team/invites/{id}", ownerOnly(h.RevokeInvite))
	mux.Handle("PATCH /api/v1/team/members/{id}", ownerOnly(h.UpdateMember))

	if deps.MediaSvc != nil {
		mux.Handle("GET /api/v1/media", authMW(http.HandlerFunc(h.ListMedia)))
		mux.Handle("POST /api/v1/media/upload", authMW(http.HandlerFunc(h.UploadMedia)))
		mux.Handle("DELETE /api/v1/media/{id}", authMW(http.HandlerFunc(h.DeleteMedia)))
		mux.HandleFunc("GET /media/files/{path...}", h.ServeLocalMedia)
	}
	if deps.AcctSvc != nil {
		mux.Handle("GET /api/v1/accounts", authMW(http.HandlerFunc(h.ListAccounts)))
		mux.Handle("POST /api/v1/accounts/mock", ownerOnly(h.CreateMockAccount))
		mux.Handle("POST /api/v1/accounts/{id}/refresh", ownerOnly(h.RefreshAccountToken))
		mux.Handle("DELETE /api/v1/accounts/{id}", ownerOnly(h.DisconnectAccount))
		mux.Handle("GET /api/v1/oauth/{platform}/start", ownerOnly(h.OAuthStart))
		mux.Handle("GET /api/v1/oauth/{platform}/callback", ownerOnly(h.OAuthCallback))
	}
	if deps.PostSvc != nil {
		mux.Handle("GET /api/v1/posts", authMW(http.HandlerFunc(h.ListPosts)))
		mux.Handle("POST /api/v1/posts", authMW(http.HandlerFunc(h.CreatePost)))
		mux.Handle("GET /api/v1/posts/{id}", authMW(http.HandlerFunc(h.GetPost)))
		mux.Handle("PATCH /api/v1/posts/{id}", authMW(http.HandlerFunc(h.UpdatePost)))
		mux.Handle("DELETE /api/v1/posts/{id}", authMW(http.HandlerFunc(h.DeletePost)))
		mux.Handle("POST /api/v1/posts/{id}/duplicate", authMW(http.HandlerFunc(h.DuplicatePost)))
		mux.Handle("POST /api/v1/posts/{id}/schedule", authMW(http.HandlerFunc(h.SchedulePost)))
		mux.Handle("POST /api/v1/posts/{id}/unschedule", authMW(http.HandlerFunc(h.UnschedulePost)))
		mux.Handle("POST /api/v1/posts/{id}/publish-now", authMW(http.HandlerFunc(h.PublishNowPost)))
		mux.Handle("POST /api/v1/posts/{id}/retry", authMW(http.HandlerFunc(h.RetryPost)))
	}
	if deps.NotifSvc != nil {
		mux.Handle("GET /api/v1/notifications", authMW(http.HandlerFunc(h.ListNotifications)))
		mux.Handle("POST /api/v1/notifications/read-all", authMW(http.HandlerFunc(h.MarkNotificationsRead)))
		mux.Handle("POST /api/v1/workspace/test-webhook", ownerOnly(h.TestWebhook))
	}

	var spa http.Handler
	if deps.SPAFS != nil {
		spa = web.SPAHandler(deps.SPAFS)
	}
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" || strings.HasPrefix(r.URL.Path, "/media/files/") || spa == nil {
			mux.ServeHTTP(w, r)
			return
		}
		spa.ServeHTTP(w, r)
	})

	return SecurityHeaders(CSRFOriginCheck(cfg.AppURL)(APIJSONErrorWrapper(root)))
}

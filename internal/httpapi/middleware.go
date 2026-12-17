package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

type ctxKey string

const sessionUserKey ctxKey = "sessionUser"

func withSessionUser(ctx context.Context, su *auth.SessionUser) context.Context {
	return context.WithValue(ctx, sessionUserKey, su)
}

func UserFromContext(ctx context.Context) (*auth.SessionUser, bool) {
	su, ok := ctx.Value(sessionUserKey).(*auth.SessionUser)
	return su, ok && su != nil
}

func SecurityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com data:; img-src 'self' data: blob: https:; media-src 'self' blob: https:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}

type apiErrorResponseWriter struct {
	http.ResponseWriter
	intercepted bool
}

func (w *apiErrorResponseWriter) WriteHeader(code int) {
	if code == http.StatusMethodNotAllowed {
		w.intercepted = true
		w.ResponseWriter.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.ResponseWriter.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.ResponseWriter.Write([]byte(`{"error":{"code":"METHOD_NOT_ALLOWED","message":"Method not allowed"}}`))
		return
	}
	ct := strings.ToLower(w.ResponseWriter.Header().Get("Content-Type"))
	if code == http.StatusNotFound && (ct == "" || strings.HasPrefix(ct, "text/plain")) {
		w.intercepted = true
		w.ResponseWriter.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.ResponseWriter.WriteHeader(http.StatusNotFound)
		_, _ = w.ResponseWriter.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"API endpoint not found"}}`))
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *apiErrorResponseWriter) Write(b []byte) (int, error) {
	if w.intercepted {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

// APIJSONErrorWrapper ensures Go ServeMux 404 and 405 responses on /api/* emit JSON.
func APIJSONErrorWrapper(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(&apiErrorResponseWriter{ResponseWriter: w}, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func CSRFOriginCheck(appURL string) func(http.Handler) http.Handler {
	parsedApp, _ := url.Parse(appURL)
	allowedOrigin := strings.ToLower(parsedApp.Scheme + "://" + parsedApp.Host)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
			if origin != "" {
				if origin == allowedOrigin || strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") {
					next.ServeHTTP(w, r)
					return
				}
				WriteError(w, auth.NewError(http.StatusForbidden, "CSRF_ORIGIN_MISMATCH", "Cross-origin mutation blocked", nil))
				return
			}
			if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
				if u, err := url.Parse(ref); err == nil {
					refOrigin := strings.ToLower(u.Scheme + "://" + u.Host)
					if refOrigin == allowedOrigin || strings.HasPrefix(refOrigin, "http://localhost:") || strings.HasPrefix(refOrigin, "http://127.0.0.1:") {
						next.ServeHTTP(w, r)
						return
					}
				}
				WriteError(w, auth.NewError(http.StatusForbidden, "CSRF_ORIGIN_MISMATCH", "Cross-origin referer blocked", nil))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func AuthMiddleware(svc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(auth.SessionCookieName)
			if err != nil {
				WriteError(w, auth.NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Authentication required", nil))
				return
			}
			su, err := svc.Authenticate(r.Context(), cookie.Value)
			if err != nil {
				WriteError(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(withSessionUser(r.Context(), su)))
		})
	}
}

func RequireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		su, ok := UserFromContext(r.Context())
		if !ok {
			WriteError(w, auth.NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Authentication required", nil))
			return
		}
		if su.User.Role != "owner" {
			WriteError(w, auth.NewError(http.StatusForbidden, "FORBIDDEN_OWNER_ONLY", "Only workspace owners can perform this action", nil))
			return
		}
		next.ServeHTTP(w, r)
	})
}

type LoginRateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func NewLoginRateLimiter(limit int, window time.Duration) *LoginRateLimiter {
	return &LoginRateLimiter{
		limit:  limit,
		window: window,
		hits:   make(map[string][]time.Time),
	}
}

func (l *LoginRateLimiter) pruneLocked(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	list := l.hits[key]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = kept
	return kept
}

func (l *LoginRateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.pruneLocked(key, time.Now())
	return len(kept) < l.limit
}

func (l *LoginRateLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.pruneLocked(key, now)
	l.hits[key] = append(kept, now)
}

func (l *LoginRateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

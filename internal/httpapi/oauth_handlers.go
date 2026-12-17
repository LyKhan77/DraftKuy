package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/oauth"
	"github.com/draftkuy/draftkuy/internal/publisher"
)

func (h *Handler) setOAuthStateCookie(w http.ResponseWriter, val string) {
	http.SetCookie(w, &http.Cookie{
		Name:     oauth.StateCookieName,
		Value:    val,
		Path:     "/api/v1/oauth",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
}

func (h *Handler) clearOAuthStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     oauth.StateCookieName,
		Value:    "",
		Path:     "/api/v1/oauth",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (h *Handler) oauthRedirectURI(platform string) string {
	return strings.TrimRight(h.appURL, "/") + "/api/v1/oauth/" + platform + "/callback"
}

func (h *Handler) OAuthStart(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	platform := strings.ToLower(strings.TrimSpace(r.PathValue("platform")))
	if platform != "x" && platform != "instagram" && platform != "tiktok" {
		WriteError(w, auth.NewError(http.StatusBadRequest, "VALIDATION_INVALID_OPTION", "Unsupported platform", nil))
		return
	}
	if !h.oauthConfigured[platform] || h.adapters[platform] == nil {
		WriteError(w, auth.NewError(http.StatusServiceUnavailable, "OAUTH_NOT_CONFIGURED", "OAuth credentials for this platform are not configured", nil))
		return
	}

	state, verifier, challenge, err := oauth.GeneratePKCE()
	if err != nil {
		WriteError(w, err)
		return
	}
	sealed, err := oauth.SealState(h.encKey, oauth.StatePayload{
		State:        state,
		CodeVerifier: verifier,
		WorkspaceID:  su.Workspace.ID,
		UserID:       su.User.ID,
		Platform:     platform,
		ExpiresAt:    time.Now().UTC().Add(10 * time.Minute),
	})
	if err != nil {
		WriteError(w, err)
		return
	}

	h.setOAuthStateCookie(w, sealed)
	authURL := h.adapters[platform].BuildAuthURL(state, challenge, h.oauthRedirectURI(platform))
	if r.URL.Query().Get("format") == "json" {
		WriteJSON(w, http.StatusOK, map[string]string{"url": authURL})
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *Handler) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	platform := strings.ToLower(strings.TrimSpace(r.PathValue("platform")))
	h.clearOAuthStateCookie(w)

	q := r.URL.Query()
	if errCode := strings.TrimSpace(q.Get("error")); errCode != "" {
		http.Redirect(w, r, strings.TrimRight(h.appURL, "/")+"/settings?oauth_error="+url.QueryEscape(errCode), http.StatusFound)
		return
	}

	adapter := h.adapters[platform]
	if !h.oauthConfigured[platform] || adapter == nil {
		WriteError(w, auth.NewError(http.StatusServiceUnavailable, "OAUTH_NOT_CONFIGURED", "OAuth credentials for this platform are not configured", nil))
		return
	}

	c, err := r.Cookie(oauth.StateCookieName)
	if err != nil {
		WriteError(w, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "Missing OAuth state cookie", nil))
		return
	}
	payload, err := oauth.OpenState(h.encKey, c.Value)
	if err != nil {
		WriteError(w, err)
		return
	}
	if payload.State != q.Get("state") || payload.Platform != platform || payload.WorkspaceID != su.Workspace.ID {
		WriteError(w, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "OAuth state mismatch", nil))
		return
	}

	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		WriteError(w, auth.NewError(http.StatusBadRequest, "OAUTH_EXCHANGE_FAILED", "Missing authorization code", nil))
		return
	}

	toks, prof, err := adapter.ExchangeCode(r.Context(), code, payload.CodeVerifier, h.oauthRedirectURI(platform))
	if err != nil {
		WriteError(w, auth.NewError(http.StatusBadGateway, "OAUTH_EXCHANGE_FAILED", err.Error(), nil))
		return
	}

	_, err = h.acctSvc.UpsertOAuthAccount(r.Context(), su.Workspace.ID, platform, accounts.UpsertOAuthInput{
		ExternalAccountID: prof.ExternalAccountID,
		Username:          prof.Username,
		DisplayName:       prof.DisplayName,
		AvatarURL:         prof.AvatarURL,
		AccessToken:       toks.AccessToken,
		RefreshToken:      toks.RefreshToken,
		ExpiresAt:         toks.ExpiresAt,
	})
	if err != nil {
		WriteError(w, err)
		return
	}

	http.Redirect(w, r, strings.TrimRight(h.appURL, "/")+"/settings?oauth_connected="+url.QueryEscape(platform), http.StatusFound)
}

func (h *Handler) RefreshAccountToken(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	toks, err := h.acctSvc.GetWithTokens(r.Context(), su.Workspace.ID, r.PathValue("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if toks.Account.IsMock {
		WriteError(w, auth.NewError(http.StatusBadRequest, "MOCK_ACCOUNT_NO_REFRESH", "Simulated accounts do not have live tokens to refresh", nil))
		return
	}
	adapter := h.adapters[toks.Account.Platform]
	if adapter == nil {
		WriteError(w, auth.NewError(http.StatusServiceUnavailable, "OAUTH_NOT_CONFIGURED", "Live adapter for this platform is not configured", nil))
		return
	}

	cred := toks.RefreshToken
	if cred == "" && toks.Account.Platform == "instagram" {
		cred = toks.AccessToken
	}
	if cred == "" {
		_ = h.acctSvc.SetHealth(r.Context(), su.Workspace.ID, toks.Account.ID, "reconnect_required", "No refresh token stored")
		WriteError(w, auth.NewError(http.StatusUnprocessableEntity, "OAUTH_REFRESH_FAILED", "No refresh token stored; reconnect account", nil))
		return
	}

	nextToks, err := adapter.RefreshToken(r.Context(), cred)
	if err != nil {
		var pErr *publisher.PermanentError
		if errors.As(err, &pErr) {
			_ = h.acctSvc.SetHealth(r.Context(), su.Workspace.ID, toks.Account.ID, "reconnect_required", err.Error())
		}
		WriteError(w, auth.NewError(http.StatusBadGateway, "OAUTH_REFRESH_FAILED", err.Error(), nil))
		return
	}

	updated, err := h.acctSvc.UpdateTokens(r.Context(), su.Workspace.ID, toks.Account.ID, nextToks.AccessToken, nextToks.RefreshToken, nextToks.ExpiresAt)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

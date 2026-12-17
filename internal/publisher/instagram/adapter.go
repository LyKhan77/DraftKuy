package instagram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/validator"
)

type Config struct {
	AppID           string
	AppSecret       string
	AuthBaseURL     string
	TokenBaseURL    string
	GraphRootURL    string
	GraphAPIVersion string
	HTTPClient      *http.Client
	PollInterval    time.Duration
}

type Adapter struct {
	cfg Config
}

func New(cfg Config) *Adapter {
	if strings.TrimSpace(cfg.AuthBaseURL) == "" {
		cfg.AuthBaseURL = "https://www.instagram.com"
	}
	if strings.TrimSpace(cfg.TokenBaseURL) == "" {
		cfg.TokenBaseURL = "https://api.instagram.com"
	}
	if strings.TrimSpace(cfg.GraphRootURL) == "" {
		cfg.GraphRootURL = "https://graph.instagram.com"
	}
	if strings.TrimSpace(cfg.GraphAPIVersion) == "" {
		cfg.GraphAPIVersion = "v27.0"
	}
	cfg.AuthBaseURL = strings.TrimRight(cfg.AuthBaseURL, "/")
	cfg.TokenBaseURL = strings.TrimRight(cfg.TokenBaseURL, "/")
	cfg.GraphRootURL = strings.TrimRight(cfg.GraphRootURL, "/")
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 3 * time.Second
	}
	return &Adapter{cfg: cfg}
}

func (a *Adapter) Platform() string { return "instagram" }

func (a *Adapter) graphBase() string {
	return a.cfg.GraphRootURL + "/" + strings.Trim(a.cfg.GraphAPIVersion, "/")
}

func (a *Adapter) BuildAuthURL(state, _ string, redirectURI string) string {
	v := url.Values{}
	v.Set("enable_fb_login", "0")
	v.Set("force_authentication", "1")
	v.Set("client_id", a.cfg.AppID)
	v.Set("redirect_uri", redirectURI)
	v.Set("response_type", "code")
	v.Set("scope", "instagram_business_basic,instagram_business_content_publish")
	v.Set("state", state)
	return a.cfg.AuthBaseURL + "/oauth/authorize?" + v.Encode()
}

func (a *Adapter) ExchangeCode(ctx context.Context, code, _ string, redirectURI string) (publisher.TokenSet, publisher.AccountProfile, error) {
	form := url.Values{}
	form.Set("client_id", a.cfg.AppID)
	form.Set("client_secret", a.cfg.AppSecret)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	form.Set("code", code)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.TokenBaseURL+"/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, publisher.AccountProfile{}, classifyHTTPError(resp.StatusCode, "IG_OAUTH_ERROR", string(body))
	}
	var shortResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &shortResp); err != nil || shortResp.AccessToken == "" {
		return publisher.TokenSet{}, publisher.AccountProfile{}, &publisher.PermanentError{Code: "IG_OAUTH_ERROR", Message: "Missing access_token in code exchange"}
	}

	// Exchange short-lived token for 60-day long-lived token
	q := url.Values{}
	q.Set("grant_type", "ig_exchange_token")
	q.Set("client_secret", a.cfg.AppSecret)
	q.Set("access_token", shortResp.AccessToken)
	exReq, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.GraphRootURL+"/access_token?"+q.Encode(), nil)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	resp, body, err = a.doHTTP(exReq)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, publisher.AccountProfile{}, classifyHTTPError(resp.StatusCode, "IG_EXCHANGE_ERROR", string(body))
	}
	var longResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &longResp); err != nil || longResp.AccessToken == "" {
		return publisher.TokenSet{}, publisher.AccountProfile{}, &publisher.PermanentError{Code: "IG_EXCHANGE_ERROR", Message: "Missing long-lived access_token"}
	}
	var exp *time.Time
	if longResp.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(longResp.ExpiresIn) * time.Second)
		exp = &t
	}

	// Fetch profile from Graph API
	profReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		a.graphBase()+"/me?fields=id,username,name,profile_picture_url&access_token="+url.QueryEscape(longResp.AccessToken), nil)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	resp, body, err = a.doHTTP(profReq)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, publisher.AccountProfile{}, classifyHTTPError(resp.StatusCode, "IG_PROFILE_ERROR", string(body))
	}
	var prof struct {
		ID         string `json:"id"`
		Username   string `json:"username"`
		Name       string `json:"name"`
		PictureURL string `json:"profile_picture_url"`
	}
	if err := json.Unmarshal(body, &prof); err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	uname := strings.TrimSpace(prof.Username)
	if uname != "" && !strings.HasPrefix(uname, "@") {
		uname = "@" + uname
	}
	return publisher.TokenSet{
			AccessToken: longResp.AccessToken,
			ExpiresAt:   exp,
		}, publisher.AccountProfile{
			ExternalAccountID: prof.ID,
			Username:          uname,
			DisplayName:       prof.Name,
			AvatarURL:         prof.PictureURL,
		}, nil
}

func (a *Adapter) RefreshToken(ctx context.Context, refreshToken string) (publisher.TokenSet, error) {
	q := url.Values{}
	q.Set("grant_type", "ig_refresh_token")
	q.Set("access_token", refreshToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.GraphRootURL+"/refresh_access_token?"+q.Encode(), nil)
	if err != nil {
		return publisher.TokenSet{}, err
	}
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return publisher.TokenSet{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, classifyHTTPError(resp.StatusCode, "IG_REFRESH_ERROR", string(body))
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		return publisher.TokenSet{}, err
	}
	var exp *time.Time
	if tr.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(tr.ExpiresIn) * time.Second)
		exp = &t
	}
	return publisher.TokenSet{AccessToken: tr.AccessToken, ExpiresAt: exp}, nil
}

func (a *Adapter) ValidateDraft(ctx context.Context, account accounts.SocialAccount, caption string, media []validator.MediaInput, options json.RawMessage, customCover *validator.MediaInput) []validator.ValidationIssue {
	return validator.ValidateTarget("live", validator.TargetInput{
		SocialAccountID: account.ID,
		Platform:        "instagram",
		Disconnected:    account.DisconnectedAt != nil,
		HealthStatus:    account.HealthStatus,
		Caption:         caption,
		Media:           media,
		PlatformOptions: options,
		CustomCover:     customCover,
	})
}

func (a *Adapter) Publish(ctx context.Context, accessToken string, account accounts.SocialAccount, req publisher.PublishRequest) (publisher.PublishResult, error) {
	issues := a.ValidateDraft(ctx, account, req.Caption, req.Media, req.PlatformOptions, req.CustomCover)
	if len(issues) > 0 {
		return publisher.PublishResult{}, &publisher.PermanentError{
			HTTPStatus: http.StatusUnprocessableEntity,
			Code:       issues[0].Code,
			Message:    "Draft violates Instagram platform constraints",
		}
	}

	var opts validator.InstagramOptions
	opts.ShareToFeed = true
	if len(req.PlatformOptions) > 0 {
		_ = json.Unmarshal(req.PlatformOptions, &opts)
	}

	igUserID := account.ExternalAccountID
	var creationID string
	var err error
	hasVideo := len(req.Media) == 1 && req.Media[0].MediaKind == "video"

	if len(req.Media) > 1 {
		childIDs := make([]string, 0, len(req.Media))
		for _, m := range req.Media {
			form := url.Values{}
			form.Set("access_token", accessToken)
			form.Set("is_carousel_item", "true")
			if m.MediaKind == "video" {
				form.Set("media_type", "VIDEO")
				form.Set("video_url", m.PreviewURL)
			} else {
				form.Set("image_url", m.PreviewURL)
				if alt := strings.TrimSpace(opts.AltTexts[m.ID]); alt != "" {
					form.Set("alt_text", alt)
				}
			}
			cid, err := a.createContainer(ctx, igUserID, form)
			if err != nil {
				return publisher.PublishResult{}, err
			}
			if m.MediaKind == "video" {
				if err := a.waitContainerFinished(ctx, accessToken, cid); err != nil {
					return publisher.PublishResult{}, err
				}
			}
			childIDs = append(childIDs, cid)
		}
		parentForm := url.Values{}
		parentForm.Set("access_token", accessToken)
		parentForm.Set("media_type", "CAROUSEL")
		parentForm.Set("children", strings.Join(childIDs, ","))
		parentForm.Set("caption", req.Caption)
		creationID, err = a.createContainer(ctx, igUserID, parentForm)
	} else if hasVideo {
		form := url.Values{}
		form.Set("access_token", accessToken)
		form.Set("media_type", "REELS")
		form.Set("video_url", req.Media[0].PreviewURL)
		form.Set("caption", req.Caption)
		form.Set("share_to_feed", strconv.FormatBool(opts.ShareToFeed))
		if opts.CoverMode == "custom" && req.CustomCover != nil && req.CustomCover.PreviewURL != "" {
			form.Set("cover_url", req.CustomCover.PreviewURL)
		} else if opts.ThumbOffsetMS > 0 {
			form.Set("thumb_offset", strconv.Itoa(opts.ThumbOffsetMS))
		}
		creationID, err = a.createContainer(ctx, igUserID, form)
		if err == nil {
			err = a.waitContainerFinished(ctx, accessToken, creationID)
		}
	} else {
		form := url.Values{}
		form.Set("access_token", accessToken)
		form.Set("image_url", req.Media[0].PreviewURL)
		form.Set("caption", req.Caption)
		if alt := strings.TrimSpace(opts.AltTexts[req.Media[0].ID]); alt != "" {
			form.Set("alt_text", alt)
		}
		creationID, err = a.createContainer(ctx, igUserID, form)
	}
	if err != nil {
		return publisher.PublishResult{}, err
	}

	pubForm := url.Values{}
	pubForm.Set("access_token", accessToken)
	pubForm.Set("creation_id", creationID)
	pubReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/%s/media_publish", a.graphBase(), igUserID), strings.NewReader(pubForm.Encode()))
	if err != nil {
		return publisher.PublishResult{}, err
	}
	pubReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, body, err := a.doHTTP(pubReq)
	if err != nil {
		return publisher.PublishResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.PublishResult{}, classifyHTTPError(resp.StatusCode, "IG_PUBLISH_ERROR", string(body))
	}
	var pubResp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &pubResp); err != nil || pubResp.ID == "" {
		return publisher.PublishResult{}, &publisher.PermanentError{Code: "IG_PUBLISH_ERROR", Message: "Missing published media id"}
	}

	permalink := fmt.Sprintf("https://www.instagram.com/%s/", strings.TrimPrefix(account.Username, "@"))
	if pReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/%s?fields=permalink&access_token=%s", a.graphBase(), pubResp.ID, url.QueryEscape(accessToken)), nil); err == nil {
		if pResp, pBody, pErr := a.doHTTP(pReq); pErr == nil && pResp.StatusCode >= 200 && pResp.StatusCode < 300 {
			var p struct {
				Permalink string `json:"permalink"`
			}
			if json.Unmarshal(pBody, &p) == nil && p.Permalink != "" {
				permalink = p.Permalink
			}
		}
	}
	return publisher.PublishResult{RemotePostID: pubResp.ID, RemotePostURL: permalink}, nil
}

func (a *Adapter) createContainer(ctx context.Context, igUserID string, form url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/%s/media", a.graphBase(), igUserID), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", classifyHTTPError(resp.StatusCode, "IG_CONTAINER_ERROR", string(body))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.ID == "" {
		return "", &publisher.PermanentError{Code: "IG_CONTAINER_ERROR", Message: "Missing container id"}
	}
	return out.ID, nil
}

func (a *Adapter) waitContainerFinished(ctx context.Context, accessToken, containerID string) error {
	for attempt := 0; attempt < 40; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(a.cfg.PollInterval):
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			fmt.Sprintf("%s/%s?fields=status_code,status&access_token=%s", a.graphBase(), containerID, url.QueryEscape(accessToken)), nil)
		if err != nil {
			return err
		}
		resp, body, err := a.doHTTP(req)
		if err != nil {
			return err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return classifyHTTPError(resp.StatusCode, "IG_STATUS_ERROR", string(body))
		}
		var st struct {
			StatusCode string `json:"status_code"`
			Status     string `json:"status"`
		}
		_ = json.Unmarshal(body, &st)
		switch st.StatusCode {
		case "FINISHED", "PUBLISHED":
			return nil
		case "ERROR", "EXPIRED":
			return &publisher.PermanentError{HTTPStatus: http.StatusUnprocessableEntity, Code: "IG_CONTAINER_FAILED", Message: st.Status}
		}
	}
	return &publisher.TransientError{HTTPStatus: http.StatusGatewayTimeout, Code: "IG_CONTAINER_TIMEOUT", Message: "Timed out waiting for Instagram container processing"}
}

func (a *Adapter) doHTTP(req *http.Request) (*http.Response, []byte, error) {
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, &publisher.TransientError{Code: "IG_NETWORK_ERROR", Message: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, &publisher.TransientError{Code: "IG_READ_ERROR", Message: err.Error()}
	}
	return resp, body, nil
}

func classifyHTTPError(status int, code, body string) error {
	msg := strings.TrimSpace(body)
	if len(msg) > 240 {
		msg = msg[:240]
	}
	if status == http.StatusTooManyRequests || status >= 500 {
		return &publisher.TransientError{HTTPStatus: status, Code: code, Message: msg}
	}
	return &publisher.PermanentError{HTTPStatus: status, Code: code, Message: msg}
}

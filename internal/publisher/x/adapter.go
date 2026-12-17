package x

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/draftkuy/draftkuy/internal/validator"
)

const chunkBytes = 4 << 20 // 4 MB chunks (within X 5 MB segment limit)

type Config struct {
	ClientID     string
	ClientSecret string
	AuthBaseURL  string
	APIBaseURL   string
	HTTPClient   *http.Client
	Store        storage.StorageProvider
	PollInterval time.Duration
}

type Adapter struct {
	cfg Config
}

func New(cfg Config) *Adapter {
	if strings.TrimSpace(cfg.AuthBaseURL) == "" {
		cfg.AuthBaseURL = "https://x.com"
	}
	if strings.TrimSpace(cfg.APIBaseURL) == "" {
		cfg.APIBaseURL = "https://api.x.com"
	}
	cfg.AuthBaseURL = strings.TrimRight(cfg.AuthBaseURL, "/")
	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 2 * time.Second
	}
	return &Adapter{cfg: cfg}
}

func (a *Adapter) Platform() string { return "x" }

func (a *Adapter) BuildAuthURL(state, codeChallenge, redirectURI string) string {
	v := url.Values{}
	v.Set("response_type", "code")
	v.Set("client_id", a.cfg.ClientID)
	v.Set("redirect_uri", redirectURI)
	v.Set("scope", "tweet.read tweet.write users.read media.write offline.access")
	v.Set("state", state)
	v.Set("code_challenge", codeChallenge)
	v.Set("code_challenge_method", "S256")
	return a.cfg.AuthBaseURL + "/i/oauth2/authorize?" + v.Encode()
}

func (a *Adapter) ExchangeCode(ctx context.Context, code, codeVerifier, redirectURI string) (publisher.TokenSet, publisher.AccountProfile, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", codeVerifier)
	form.Set("client_id", a.cfg.ClientID)

	toks, err := a.postToken(ctx, form)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.APIBaseURL+"/2/users/me?user.fields=profile_image_url,name,username", nil)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+toks.AccessToken)
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, publisher.AccountProfile{}, classifyHTTPError(resp.StatusCode, "X_PROFILE_ERROR", string(body))
	}

	var profResp struct {
		Data struct {
			ID              string `json:"id"`
			Username        string `json:"username"`
			Name            string `json:"name"`
			ProfileImageURL string `json:"profile_image_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &profResp); err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	uname := strings.TrimSpace(profResp.Data.Username)
	if uname != "" && !strings.HasPrefix(uname, "@") {
		uname = "@" + uname
	}
	return toks, publisher.AccountProfile{
		ExternalAccountID: profResp.Data.ID,
		Username:          uname,
		DisplayName:       profResp.Data.Name,
		AvatarURL:         profResp.Data.ProfileImageURL,
	}, nil
}

func (a *Adapter) RefreshToken(ctx context.Context, refreshToken string) (publisher.TokenSet, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", a.cfg.ClientID)
	return a.postToken(ctx, form)
}

func (a *Adapter) postToken(ctx context.Context, form url.Values) (publisher.TokenSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/2/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return publisher.TokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if a.cfg.ClientSecret != "" {
		creds := base64.StdEncoding.EncodeToString([]byte(a.cfg.ClientID + ":" + a.cfg.ClientSecret))
		req.Header.Set("Authorization", "Basic "+creds)
	}
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return publisher.TokenSet{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, classifyHTTPError(resp.StatusCode, "X_OAUTH_ERROR", string(body))
	}
	var tr struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		return publisher.TokenSet{}, err
	}
	var exp *time.Time
	if tr.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(tr.ExpiresIn) * time.Second)
		exp = &t
	}
	return publisher.TokenSet{
		AccessToken:  tr.AccessToken,
		RefreshToken: tr.RefreshToken,
		ExpiresAt:    exp,
	}, nil
}

func (a *Adapter) ValidateDraft(ctx context.Context, account accounts.SocialAccount, caption string, media []validator.MediaInput, options json.RawMessage, customCover *validator.MediaInput) []validator.ValidationIssue {
	return validator.ValidateTarget("live", validator.TargetInput{
		SocialAccountID: account.ID,
		Platform:        "x",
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
			Message:    "Draft violates X platform constraints",
		}
	}

	mediaIDs := make([]string, 0, len(req.Media))
	for _, m := range req.Media {
		mid, err := a.uploadMediaV2(ctx, accessToken, m)
		if err != nil {
			return publisher.PublishResult{}, err
		}
		mediaIDs = append(mediaIDs, mid)
	}

	payload := map[string]any{"text": req.Caption}
	if len(mediaIDs) > 0 {
		payload["media"] = map[string]any{"media_ids": mediaIDs}
	}
	raw, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/2/tweets", bytes.NewReader(raw))
	if err != nil {
		return publisher.PublishResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+accessToken)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, body, err := a.doHTTP(httpReq)
	if err != nil {
		return publisher.PublishResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.PublishResult{}, classifyHTTPError(resp.StatusCode, "X_TWEET_ERROR", string(body))
	}

	var twResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &twResp); err != nil {
		return publisher.PublishResult{}, err
	}
	handle := strings.TrimPrefix(strings.TrimSpace(account.Username), "@")
	if handle == "" {
		handle = "i/web"
	}
	return publisher.PublishResult{
		RemotePostID:  twResp.Data.ID,
		RemotePostURL: fmt.Sprintf("https://x.com/%s/status/%s", handle, twResp.Data.ID),
	}, nil
}

func (a *Adapter) readMediaBytes(ctx context.Context, m validator.MediaInput) ([]byte, error) {
	if a.cfg.Store != nil && m.StorageKey != "" {
		rc, _, err := a.cfg.Store.Open(ctx, m.StorageKey)
		if err == nil {
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	if m.PreviewURL != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.PreviewURL, nil)
		if err != nil {
			return nil, err
		}
		resp, body, err := a.doHTTP(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, classifyHTTPError(resp.StatusCode, "MEDIA_FETCH_ERROR", string(body))
		}
		return body, nil
	}
	return nil, &publisher.PermanentError{HTTPStatus: http.StatusBadRequest, Code: "MEDIA_UNAVAILABLE", Message: "Media asset content unavailable"}
}

func (a *Adapter) uploadMediaV2(ctx context.Context, accessToken string, m validator.MediaInput) (string, error) {
	data, err := a.readMediaBytes(ctx, m)
	if err != nil {
		return "", err
	}
	category := "tweet_image"
	if m.MediaKind == "video" {
		category = "tweet_video"
	}

	initBody, _ := json.Marshal(map[string]any{
		"total_bytes":    len(data),
		"media_type":     m.MimeType,
		"media_category": category,
	})
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/2/media/upload/initialize", bytes.NewReader(initBody))
	if err != nil {
		return "", err
	}
	initReq.Header.Set("Authorization", "Bearer "+accessToken)
	initReq.Header.Set("Content-Type", "application/json")
	resp, body, err := a.doHTTP(initReq)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", classifyHTTPError(resp.StatusCode, "X_MEDIA_INIT_ERROR", string(body))
	}
	var initResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &initResp); err != nil || initResp.Data.ID == "" {
		return "", &publisher.PermanentError{Code: "X_MEDIA_INIT_ERROR", Message: "Missing media_id from initialize"}
	}
	mediaID := initResp.Data.ID

	for segIdx, offset := 0, 0; offset < len(data); segIdx, offset = segIdx+1, offset+chunkBytes {
		end := offset + chunkBytes
		if end > len(data) {
			end = len(data)
		}
		var mpBuf bytes.Buffer
		mw := multipart.NewWriter(&mpBuf)
		_ = mw.WriteField("segment_index", strconv.Itoa(segIdx))
		fw, _ := mw.CreateFormFile("media", "chunk")
		_, _ = fw.Write(data[offset:end])
		_ = mw.Close()

		appReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/2/media/upload/"+mediaID+"/append", &mpBuf)
		if err != nil {
			return "", err
		}
		appReq.Header.Set("Authorization", "Bearer "+accessToken)
		appReq.Header.Set("Content-Type", mw.FormDataContentType())
		resp, body, err := a.doHTTP(appReq)
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", classifyHTTPError(resp.StatusCode, "X_MEDIA_APPEND_ERROR", string(body))
		}
	}

	finReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/2/media/upload/"+mediaID+"/finalize", bytes.NewReader([]byte("{}")))
	if err != nil {
		return "", err
	}
	finReq.Header.Set("Authorization", "Bearer "+accessToken)
	finReq.Header.Set("Content-Type", "application/json")
	resp, body, err = a.doHTTP(finReq)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", classifyHTTPError(resp.StatusCode, "X_MEDIA_FINALIZE_ERROR", string(body))
	}

	var finResp struct {
		Data struct {
			ProcessingInfo *struct {
				State string `json:"state"`
			} `json:"processing_info"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &finResp)
	if finResp.Data.ProcessingInfo == nil || finResp.Data.ProcessingInfo.State == "succeeded" {
		return mediaID, nil
	}

	for attempt := 0; attempt < 30; attempt++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(a.cfg.PollInterval):
		}
		stReq, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.APIBaseURL+"/2/media/upload?command=STATUS&media_id="+url.QueryEscape(mediaID), nil)
		if err != nil {
			return "", err
		}
		stReq.Header.Set("Authorization", "Bearer "+accessToken)
		resp, body, err := a.doHTTP(stReq)
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", classifyHTTPError(resp.StatusCode, "X_MEDIA_STATUS_ERROR", string(body))
		}
		var stResp struct {
			Data struct {
				ProcessingInfo *struct {
					State string `json:"state"`
					Error *struct {
						Message string `json:"message"`
					} `json:"error"`
				} `json:"processing_info"`
			} `json:"data"`
		}
		_ = json.Unmarshal(body, &stResp)
		if stResp.Data.ProcessingInfo == nil || stResp.Data.ProcessingInfo.State == "succeeded" {
			return mediaID, nil
		}
		if stResp.Data.ProcessingInfo.State == "failed" {
			msg := "X media processing failed"
			if stResp.Data.ProcessingInfo.Error != nil && stResp.Data.ProcessingInfo.Error.Message != "" {
				msg = stResp.Data.ProcessingInfo.Error.Message
			}
			return "", &publisher.PermanentError{HTTPStatus: http.StatusUnprocessableEntity, Code: "X_MEDIA_PROCESSING_FAILED", Message: msg}
		}
	}
	return "", &publisher.TransientError{HTTPStatus: http.StatusGatewayTimeout, Code: "X_MEDIA_TIMEOUT", Message: "Timed out waiting for X media processing"}
}

func (a *Adapter) doHTTP(req *http.Request) (*http.Response, []byte, error) {
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, &publisher.TransientError{Code: "X_NETWORK_ERROR", Message: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, &publisher.TransientError{Code: "X_READ_ERROR", Message: err.Error()}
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

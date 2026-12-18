package tiktok

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/draftkuy/draftkuy/internal/validator"
)

const (
	ttMaxSingleChunkBytes = 64 << 20 // 64 MiB single-chunk upload threshold
	ttMultiChunkBytes     = 10 << 20 // 10 MiB chunk size (within TikTok 5 MB–64 MB limit)
)

type Config struct {
	ClientKey    string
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
		cfg.AuthBaseURL = "https://www.tiktok.com"
	}
	if strings.TrimSpace(cfg.APIBaseURL) == "" {
		cfg.APIBaseURL = "https://open.tiktokapis.com"
	}
	cfg.AuthBaseURL = strings.TrimRight(cfg.AuthBaseURL, "/")
	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 3 * time.Second
	}
	return &Adapter{cfg: cfg}
}

func (a *Adapter) Platform() string { return "tiktok" }

func (a *Adapter) BuildAuthURL(state, _ string, redirectURI string) string {
	v := url.Values{}
	v.Set("client_key", a.cfg.ClientKey)
	v.Set("response_type", "code")
	v.Set("scope", "user.info.basic,video.upload,video.publish")
	v.Set("redirect_uri", redirectURI)
	v.Set("state", state)
	return a.cfg.AuthBaseURL + "/v2/auth/authorize/?" + v.Encode()
}

func (a *Adapter) ExchangeCode(ctx context.Context, code, _ string, redirectURI string) (publisher.TokenSet, publisher.AccountProfile, error) {
	form := url.Values{}
	form.Set("client_key", a.cfg.ClientKey)
	form.Set("client_secret", a.cfg.ClientSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)

	toks, err := a.postToken(ctx, form)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		a.cfg.APIBaseURL+"/v2/user/info/?fields=open_id,avatar_url,display_name", nil)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+toks.AccessToken)
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, publisher.AccountProfile{}, classifyHTTPError(resp.StatusCode, "TIKTOK_PROFILE_ERROR", string(body))
	}

	var uResp struct {
		Data struct {
			User struct {
				OpenID      string `json:"open_id"`
				Username    string `json:"username"`
				DisplayName string `json:"display_name"`
				AvatarURL   string `json:"avatar_url"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &uResp); err != nil {
		return publisher.TokenSet{}, publisher.AccountProfile{}, err
	}
	uname := strings.TrimSpace(uResp.Data.User.Username)
	if uname == "" {
		uname = strings.TrimSpace(uResp.Data.User.DisplayName)
	}
	if uname != "" && !strings.HasPrefix(uname, "@") {
		uname = "@" + uname
	}
	return toks, publisher.AccountProfile{
		ExternalAccountID: uResp.Data.User.OpenID,
		Username:          uname,
		DisplayName:       uResp.Data.User.DisplayName,
		AvatarURL:         uResp.Data.User.AvatarURL,
	}, nil
}

func (a *Adapter) RefreshToken(ctx context.Context, refreshToken string) (publisher.TokenSet, error) {
	form := url.Values{}
	form.Set("client_key", a.cfg.ClientKey)
	form.Set("client_secret", a.cfg.ClientSecret)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	return a.postToken(ctx, form)
}

func (a *Adapter) postToken(ctx context.Context, form url.Values) (publisher.TokenSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/v2/oauth/token/", strings.NewReader(form.Encode()))
	if err != nil {
		return publisher.TokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return publisher.TokenSet{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.TokenSet{}, classifyHTTPError(resp.StatusCode, "TIKTOK_OAUTH_ERROR", string(body))
	}
	var tr struct {
		AccessToken      string `json:"access_token"`
		RefreshToken     string `json:"refresh_token"`
		ExpiresIn        int    `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		return publisher.TokenSet{}, err
	}
	if tr.Error != "" || tr.AccessToken == "" {
		msg := strings.TrimSpace(tr.ErrorDescription)
		if msg == "" {
			msg = strings.TrimSpace(tr.Error)
		}
		if msg == "" {
			msg = "Missing access_token in TikTok OAuth response"
		}
		return publisher.TokenSet{}, &publisher.PermanentError{
			HTTPStatus: resp.StatusCode,
			Code:       "TIKTOK_OAUTH_ERROR",
			Message:    msg,
		}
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
		Platform:        "tiktok",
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
			Message:    "Draft violates TikTok platform constraints",
		}
	}

	opts := validator.TikTokOptions{
		PublishMode:  "inbox_draft",
		PrivacyLevel: "SELF_ONLY",
		AllowComment: true,
		AllowDuet:    true,
		AllowStitch:  true,
	}
	if len(req.PlatformOptions) > 0 {
		_ = json.Unmarshal(req.PlatformOptions, &opts)
		if opts.PublishMode == "" {
			opts.PublishMode = "inbox_draft"
		}
	}

	var videoData []byte
	var chunkSize int64
	var totalChunks int
	useFileUpload := a.cfg.Store != nil && req.Media[0].StorageKey != ""

	var sourceInfo map[string]any
	if useFileUpload {
		rc, _, err := a.cfg.Store.Open(ctx, req.Media[0].StorageKey)
		if err != nil {
			return publisher.PublishResult{}, &publisher.PermanentError{
				HTTPStatus: http.StatusBadRequest,
				Code:       "MEDIA_UNAVAILABLE",
				Message:    "Failed to open stored media file for TikTok upload",
			}
		}
		videoData, err = io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || len(videoData) == 0 {
			return publisher.PublishResult{}, &publisher.PermanentError{
				HTTPStatus: http.StatusBadRequest,
				Code:       "MEDIA_UNAVAILABLE",
				Message:    "Media asset content unavailable or empty",
			}
		}
		totalBytes := int64(len(videoData))
		if totalBytes <= ttMaxSingleChunkBytes {
			chunkSize = totalBytes
			totalChunks = 1
		} else {
			chunkSize = ttMultiChunkBytes
			totalChunks = int(totalBytes / chunkSize)
		}
		sourceInfo = map[string]any{
			"source":            "FILE_UPLOAD",
			"video_size":        totalBytes,
			"chunk_size":        chunkSize,
			"total_chunk_count": totalChunks,
		}
	} else {
		sourceInfo = map[string]any{
			"source":    "PULL_FROM_URL",
			"video_url": req.Media[0].PreviewURL,
		}
	}

	var endpoint string
	var initPayload map[string]any

	if opts.PublishMode == "direct_post" {
		if err := a.queryCreatorInfo(ctx, accessToken); err != nil {
			return publisher.PublishResult{}, err
		}
		privacy := opts.PrivacyLevel
		if privacy == "" {
			privacy = "SELF_ONLY"
		}
		endpoint = a.cfg.APIBaseURL + "/v2/post/publish/video/init/"
		initPayload = map[string]any{
			"post_info": map[string]any{
				"title":                    req.Caption,
				"privacy_level":            privacy,
				"disable_comment":          !opts.AllowComment,
				"disable_duet":             !opts.AllowDuet,
				"disable_stitch":           !opts.AllowStitch,
				"video_cover_timestamp_ms": opts.VideoCoverTimestampMS,
			},
			"source_info": sourceInfo,
		}
	} else {
		endpoint = a.cfg.APIBaseURL + "/v2/post/publish/inbox/video/init/"
		initPayload = map[string]any{
			"source_info": sourceInfo,
		}
	}

	bodyBytes, _ := json.Marshal(initPayload)
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return publisher.PublishResult{}, err
	}
	initReq.Header.Set("Authorization", "Bearer "+accessToken)
	initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	resp, respBody, err := a.doHTTP(initReq)
	if err != nil {
		return publisher.PublishResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return publisher.PublishResult{}, classifyHTTPError(resp.StatusCode, "TIKTOK_INIT_ERROR", string(respBody))
	}

	var initResp struct {
		Data struct {
			PublishID string `json:"publish_id"`
			UploadURL string `json:"upload_url"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &initResp); err != nil {
		return publisher.PublishResult{}, err
	}
	if initResp.Error.Code != "" && initResp.Error.Code != "ok" {
		return publisher.PublishResult{}, &publisher.PermanentError{HTTPStatus: http.StatusBadRequest, Code: initResp.Error.Code, Message: initResp.Error.Message}
	}
	if initResp.Data.PublishID == "" {
		return publisher.PublishResult{}, &publisher.PermanentError{Code: "TIKTOK_INIT_ERROR", Message: "Missing publish_id"}
	}

	if useFileUpload {
		if strings.TrimSpace(initResp.Data.UploadURL) == "" {
			return publisher.PublishResult{}, &publisher.PermanentError{Code: "TIKTOK_INIT_ERROR", Message: "Missing upload_url from TikTok FILE_UPLOAD init"}
		}
		if err := a.uploadChunks(ctx, initResp.Data.UploadURL, req.Media[0].MimeType, videoData, chunkSize, totalChunks); err != nil {
			return publisher.PublishResult{}, err
		}
	}

	postID, err := a.pollStatus(ctx, accessToken, initResp.Data.PublishID)
	if err != nil {
		return publisher.PublishResult{}, err
	}
	if postID == "" {
		postID = initResp.Data.PublishID
	}
	handle := strings.TrimPrefix(strings.TrimSpace(account.Username), "@")
	if handle == "" {
		handle = "tiktok"
	}
	return publisher.PublishResult{
		RemotePostID:  postID,
		RemotePostURL: fmt.Sprintf("https://www.tiktok.com/@%s", handle),
	}, nil
}

func (a *Adapter) uploadChunks(ctx context.Context, uploadURL, mimeType string, data []byte, chunkSize int64, totalChunks int) error {
	ct := strings.TrimSpace(mimeType)
	if ct == "" {
		ct = "video/mp4"
	}
	totalBytes := int64(len(data))
	for i := 0; i < totalChunks; i++ {
		start := int64(i) * chunkSize
		end := start + chunkSize
		if i == totalChunks-1 {
			end = totalBytes
		}
		chunk := data[start:end]
		putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(chunk))
		if err != nil {
			return err
		}
		putReq.ContentLength = int64(len(chunk))
		putReq.Header.Set("Content-Type", ct)
		putReq.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end-1, totalBytes))
		resp, respBody, err := a.doHTTP(putReq)
		if err != nil {
			return err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return classifyHTTPError(resp.StatusCode, "TIKTOK_UPLOAD_ERROR", string(respBody))
		}
	}
	return nil
}

func (a *Adapter) queryCreatorInfo(ctx context.Context, accessToken string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/v2/post/publish/creator_info/query/", bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	resp, body, err := a.doHTTP(req)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return classifyHTTPError(resp.StatusCode, "TIKTOK_CREATOR_INFO_ERROR", string(body))
	}
	return nil
}

func (a *Adapter) pollStatus(ctx context.Context, accessToken, publishID string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"publish_id": publishID})
	for attempt := 0; attempt < 40; attempt++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(a.cfg.PollInterval):
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIBaseURL+"/v2/post/publish/status/fetch/", bytes.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		resp, body, err := a.doHTTP(req)
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", classifyHTTPError(resp.StatusCode, "TIKTOK_STATUS_ERROR", string(body))
		}
		var stResp struct {
			Data struct {
				Status     string   `json:"status"`
				FailReason string   `json:"fail_reason"`
				PublicIDs  []string `json:"publicaly_available_post_id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(body, &stResp)
		switch stResp.Data.Status {
		case "SEND_TO_USER_INBOX":
			return publishID, nil
		case "PUBLISH_COMPLETE":
			if len(stResp.Data.PublicIDs) > 0 {
				return stResp.Data.PublicIDs[0], nil
			}
			return publishID, nil
		case "FAILED":
			return "", &publisher.PermanentError{HTTPStatus: http.StatusUnprocessableEntity, Code: "TIKTOK_PUBLISH_FAILED", Message: stResp.Data.FailReason}
		}
	}
	return "", &publisher.TransientError{HTTPStatus: http.StatusGatewayTimeout, Code: "TIKTOK_TIMEOUT", Message: "Timed out waiting for TikTok publish completion"}
}

func (a *Adapter) doHTTP(req *http.Request) (*http.Response, []byte, error) {
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, &publisher.TransientError{Code: "TIKTOK_NETWORK_ERROR", Message: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, &publisher.TransientError{Code: "TIKTOK_READ_ERROR", Message: err.Error()}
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

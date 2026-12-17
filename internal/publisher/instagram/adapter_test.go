package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/validator"
)

func TestInstagramAdapterOAuthReelsCarouselAndErrors(t *testing.T) {
	var seq atomic.Int32
	var pollCount atomic.Int32
	var lastMediaForm string
	var carouselChildren int
	var failMode atomic.Value
	failMode.Store("")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oauth/access_token":
			_, _ = w.Write([]byte(`{"access_token":"ig-short-1","user_id":"ig_uid_1"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/access_token":
			if r.URL.Query().Get("grant_type") != "ig_exchange_token" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"ig-long-1","expires_in":5184000}`))

		case r.Method == http.MethodGet && r.URL.Path == "/refresh_access_token":
			_, _ = w.Write([]byte(`{"access_token":"ig-long-2","expires_in":5184000}`))

		case r.Method == http.MethodGet && r.URL.Path == "/v27.0/me":
			_, _ = w.Write([]byte(`{"id":"ig_uid_1","username":"raka.ig","name":"Raka IG","profile_picture_url":"https://cdn.example.com/ig.jpg"}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v27.0/ig_uid_1/media":
			if f := failMode.Load().(string); f == "500" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":{"message":"Upstream IG error"}}`))
				return
			} else if f == "400" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"Invalid media URL"}}`))
				return
			}
			_ = r.ParseForm()
			lastMediaForm = r.PostForm.Encode()
			if r.FormValue("is_carousel_item") == "true" {
				carouselChildren++
			}
			id := "cont_" + string(rune('a'+seq.Add(1)))
			_, _ = w.Write([]byte(`{"id":"` + id + `"}`))

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v27.0/cont_"):
			if r.URL.Query().Get("fields") == "status_code,status" {
				n := pollCount.Add(1)
				if n == 1 {
					_, _ = w.Write([]byte(`{"status_code":"IN_PROGRESS"}`))
					return
				}
				_, _ = w.Write([]byte(`{"status_code":"FINISHED"}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)

		case r.Method == http.MethodPost && r.URL.Path == "/v27.0/ig_uid_1/media_publish":
			_, _ = w.Write([]byte(`{"id":"ig_media_888"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/v27.0/ig_media_888":
			_, _ = w.Write([]byte(`{"permalink":"https://www.instagram.com/reel/ABC123/"}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ad := New(Config{
		AppID:           "ig-app-1",
		AppSecret:       "ig-sec-1",
		AuthBaseURL:     "https://www.instagram.com",
		TokenBaseURL:    srv.URL,
		GraphRootURL:    srv.URL,
		GraphAPIVersion: "v27.0",
		PollInterval:    5 * time.Millisecond,
	})

	u := ad.BuildAuthURL("st", "", "https://app.example.com/api/v1/oauth/instagram/callback")
	if !strings.Contains(u, "instagram_business_content_publish") {
		t.Fatalf("unexpected IG auth URL: %s", u)
	}

	ctx := context.Background()
	toks, prof, err := ad.ExchangeCode(ctx, "ig-code", "", "https://app.example.com/api/v1/oauth/instagram/callback")
	if err != nil || toks.AccessToken != "ig-long-1" || prof.Username != "@raka.ig" {
		t.Fatalf("ExchangeCode failed: toks=%+v prof=%+v err=%v", toks, prof, err)
	}
	ref, err := ad.RefreshToken(ctx, toks.AccessToken)
	if err != nil || ref.AccessToken != "ig-long-2" {
		t.Fatalf("RefreshToken failed: %+v err=%v", ref, err)
	}

	acct := accounts.SocialAccount{Platform: "instagram", ExternalAccountID: "ig_uid_1", Username: "@raka.ig", HealthStatus: "active"}

	// 1. Reels with custom cover
	dur := 15000
	customCover := validator.MediaInput{ID: "cov1", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 1000, PreviewURL: "https://cdn.example.com/cov.jpg"}
	reelsReq := publisher.PublishRequest{
		PostID:  "p-reels",
		Caption: "Launch Reel!",
		Media:   []validator.MediaInput{{ID: "v1", MediaKind: "video", MimeType: "video/mp4", SizeBytes: 1024 * 1024, DurationMS: &dur, PreviewURL: "https://cdn.example.com/reel.mp4"}},
		PlatformOptions: json.RawMessage(`{"share_to_feed":true,"cover_mode":"custom","cover_media_id":"cov1"}`),
		CustomCover:     &customCover,
	}
	res, err := ad.Publish(ctx, ref.AccessToken, acct, reelsReq)
	if err != nil || res.RemotePostID != "ig_media_888" || res.RemotePostURL != "https://www.instagram.com/reel/ABC123/" {
		t.Fatalf("Reels publish failed: res=%+v err=%v", res, err)
	}
	if !strings.Contains(lastMediaForm, "cover_url=") || strings.Contains(lastMediaForm, "thumb_offset=") {
		t.Fatalf("expected cover_url without thumb_offset, got form=%s", lastMediaForm)
	}

	// 2. Reels with frame offset
	reelsReq.CustomCover = nil
	reelsReq.PlatformOptions = json.RawMessage(`{"share_to_feed":false,"cover_mode":"frame","thumb_offset_ms":2500}`)
	_, err = ad.Publish(ctx, ref.AccessToken, acct, reelsReq)
	if err != nil {
		t.Fatalf("Reels frame offset publish failed: %v", err)
	}
	if !strings.Contains(lastMediaForm, "thumb_offset=2500") || !strings.Contains(lastMediaForm, "share_to_feed=false") {
		t.Fatalf("expected thumb_offset=2500 & share_to_feed=false, got form=%s", lastMediaForm)
	}

	// 3. Carousel (2 images)
	carouselReq := publisher.PublishRequest{
		PostID:  "p-car",
		Caption: "Carousel!",
		Media: []validator.MediaInput{
			{ID: "i1", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 1000, PreviewURL: "https://cdn.example.com/1.jpg"},
			{ID: "i2", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 1000, PreviewURL: "https://cdn.example.com/2.jpg"},
		},
	}
	if _, err := ad.Publish(ctx, ref.AccessToken, acct, carouselReq); err != nil || carouselChildren != 2 {
		t.Fatalf("Carousel publish failed: children=%d err=%v", carouselChildren, err)
	}

	// 4. Error classification
	failMode.Store("500")
	_, err = ad.Publish(ctx, ref.AccessToken, acct, carouselReq)
	if !publisher.IsTransient(err) {
		t.Fatalf("expected TransientError on 500, got %v", err)
	}
	failMode.Store("400")
	_, err = ad.Publish(ctx, ref.AccessToken, acct, carouselReq)
	var pErr *publisher.PermanentError
	if !errors.As(err, &pErr) || pErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("expected PermanentError 400, got %v", err)
	}
}

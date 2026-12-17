package x

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/draftkuy/draftkuy/internal/validator"
)

func TestXAdapterOAuthChunkedMediaAndTweet(t *testing.T) {
	var initCalled, appendCalled, finalizeCalled, tweetCalled atomic.Int32
	var statusPolls atomic.Int32
	var mode atomic.Value
	mode.Store("ok")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/2/oauth2/token":
			_ = r.ParseForm()
			gt := r.Form.Get("grant_type")
			if gt == "authorization_code" {
				_, _ = w.Write([]byte(`{"access_token":"x-acc-1","refresh_token":"x-ref-1","expires_in":7200}`))
				return
			}
			if gt == "refresh_token" {
				_, _ = w.Write([]byte(`{"access_token":"x-acc-2","refresh_token":"x-ref-2","expires_in":7200}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)

		case r.Method == http.MethodGet && r.URL.Path == "/2/users/me":
			_, _ = w.Write([]byte(`{"data":{"id":"x_uid_1","username":"raka_x","name":"Raka X","profile_image_url":"https://pbs.twimg.com/a.png"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/2/media/upload/initialize":
			initCalled.Add(1)
			_, _ = w.Write([]byte(`{"data":{"id":"media_999"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/2/media/upload/media_999/append":
			appendCalled.Add(1)
			if err := r.ParseMultipartForm(10 << 20); err != nil {
				t.Fatalf("append multipart parse error: %v", err)
			}
			if r.FormValue("segment_index") == "" {
				t.Fatalf("missing segment_index")
			}
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/2/media/upload/media_999/finalize":
			finalizeCalled.Add(1)
			_, _ = w.Write([]byte(`{"data":{"id":"media_999","processing_info":{"state":"in_progress","check_after_secs":0}}}`))

		case r.Method == http.MethodGet && r.URL.Path == "/2/media/upload":
			n := statusPolls.Add(1)
			if n == 1 {
				_, _ = w.Write([]byte(`{"data":{"id":"media_999","processing_info":{"state":"in_progress","check_after_secs":0}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"id":"media_999","processing_info":{"state":"succeeded"}}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/2/tweets":
			cur := mode.Load().(string)
			if cur == "rate_limit" {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"title":"Too Many Requests","detail":"Rate limit exceeded"}`))
				return
			}
			if cur == "forbidden" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"title":"Forbidden","detail":"Duplicate content"}`))
				return
			}
			tweetCalled.Add(1)
			var body struct {
				Text  string `json:"text"`
				Media *struct {
					MediaIDs []string `json:"media_ids"`
				} `json:"media"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Media == nil || len(body.Media.MediaIDs) != 1 || body.Media.MediaIDs[0] != "media_999" {
				t.Fatalf("unexpected tweet payload: %+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"data":{"id":"tweet_777"}}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	store, err := storage.NewLocal(t.TempDir(), "https://app.example.com", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 12, 12)))
	putRes, err := store.PutStream(context.Background(), "ws1/2026/12/test.png", "image/png", bytes.NewReader(pngBuf.Bytes()), int64(pngBuf.Len()))
	if err != nil {
		t.Fatal(err)
	}

	ad := New(Config{
		ClientID:     "x-cid",
		ClientSecret: "x-csec",
		AuthBaseURL:  "https://x.com",
		APIBaseURL:   srv.URL,
		Store:        store,
		PollInterval: 5 * time.Millisecond,
	})

	authURL := ad.BuildAuthURL("st1", "chal1", "https://app.example.com/api/v1/oauth/x/callback")
	if !strings.Contains(authURL, "media.write") || !strings.Contains(authURL, "code_challenge_method=S256") {
		t.Fatalf("unexpected auth URL: %s", authURL)
	}

	ctx := context.Background()
	toks, prof, err := ad.ExchangeCode(ctx, "code1", "ver1", "https://app.example.com/api/v1/oauth/x/callback")
	if err != nil || toks.AccessToken != "x-acc-1" || prof.Username != "@raka_x" {
		t.Fatalf("ExchangeCode failed: toks=%+v prof=%+v err=%v", toks, prof, err)
	}
	ref, err := ad.RefreshToken(ctx, "x-ref-1")
	if err != nil || ref.AccessToken != "x-acc-2" || ref.RefreshToken != "x-ref-2" {
		t.Fatalf("RefreshToken failed: %+v err=%v", ref, err)
	}

	acct := accounts.SocialAccount{Platform: "x", Username: "@raka_x", HealthStatus: "active"}
	req := publisher.PublishRequest{
		PostID:  "p1",
		Caption: "Halo X v2!",
		Media: []validator.MediaInput{{
			ID:         "m1",
			MediaKind:  "image",
			MimeType:   "image/png",
			SizeBytes:  int64(pngBuf.Len()),
			StorageKey: putRes.StorageKey,
		}},
	}
	res, err := ad.Publish(ctx, "x-acc-2", acct, req)
	if err != nil {
		t.Fatalf("Publish failed: %v", err)
	}
	if res.RemotePostID != "tweet_777" || res.RemotePostURL != "https://x.com/raka_x/status/tweet_777" {
		t.Fatalf("unexpected PublishResult: %+v", res)
	}
	if initCalled.Load() != 1 || appendCalled.Load() != 1 || finalizeCalled.Load() != 1 || statusPolls.Load() != 2 || tweetCalled.Load() != 1 {
		t.Fatalf("unexpected endpoint hit counts: init=%d append=%d fin=%d poll=%d tweet=%d",
			initCalled.Load(), appendCalled.Load(), finalizeCalled.Load(), statusPolls.Load(), tweetCalled.Load())
	}

	mode.Store("rate_limit")
	_, err = ad.Publish(ctx, "x-acc-2", acct, req)
	if !publisher.IsTransient(err) {
		t.Fatalf("expected TransientError on 429, got %v", err)
	}

	mode.Store("forbidden")
	_, err = ad.Publish(ctx, "x-acc-2", acct, req)
	var pErr *publisher.PermanentError
	if !errors.As(err, &pErr) || pErr.HTTPStatus != http.StatusForbidden {
		t.Fatalf("expected PermanentError 403, got %v", err)
	}
}

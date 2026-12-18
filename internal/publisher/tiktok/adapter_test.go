package tiktok

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

func TestTikTokAdapterOAuthInboxDirectAndErrors(t *testing.T) {
	var creatorQueryCalls, inboxCalls, directCalls, pollCalls atomic.Int32
	var lastDirectPayload map[string]any
	var failMode atomic.Value
	failMode.Store("")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/oauth/token/":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "authorization_code" {
				_, _ = w.Write([]byte(`{"access_token":"tt-acc-1","refresh_token":"tt-ref-1","expires_in":86400,"open_id":"tt_open_1"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"tt-acc-2","refresh_token":"tt-ref-2","expires_in":86400,"open_id":"tt_open_1"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/v2/user/info/":
			_, _ = w.Write([]byte(`{"data":{"user":{"open_id":"tt_open_1","display_name":"Raka TikTok","avatar_url":"https://cdn.example.com/tt.jpg"}},"error":{"code":"ok"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/creator_info/query/":
			creatorQueryCalls.Add(1)
			_, _ = w.Write([]byte(`{"data":{"privacy_level_options":["PUBLIC_TO_EVERYONE","MUTUAL_FOLLOW_FRIENDS","SELF_ONLY"]},"error":{"code":"ok"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/inbox/video/init/":
			inboxCalls.Add(1)
			_, _ = w.Write([]byte(`{"data":{"publish_id":"pub_inbox_1"},"error":{"code":"ok"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/video/init/":
			if f := failMode.Load().(string); f == "503" {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"Service unavailable"}}`))
				return
			} else if f == "400" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":"spam_risk_too_many_posts","message":"Blocked"}}`))
				return
			}
			directCalls.Add(1)
			_ = json.NewDecoder(r.Body).Decode(&lastDirectPayload)
			_, _ = w.Write([]byte(`{"data":{"publish_id":"pub_direct_1"},"error":{"code":"ok"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/status/fetch/":
			var body struct {
				PublishID string `json:"publish_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			n := pollCalls.Add(1)
			if n%2 == 1 {
				_, _ = w.Write([]byte(`{"data":{"status":"PROCESSING_UPLOAD"},"error":{"code":"ok"}}`))
				return
			}
			if body.PublishID == "pub_inbox_1" {
				_, _ = w.Write([]byte(`{"data":{"status":"SEND_TO_USER_INBOX"},"error":{"code":"ok"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"status":"PUBLISH_COMPLETE","publicaly_available_post_id":["74567890123"]},"error":{"code":"ok"}}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ad := New(Config{
		ClientKey:    "tt-key-1",
		ClientSecret: "tt-sec-1",
		AuthBaseURL:  "https://www.tiktok.com",
		APIBaseURL:   srv.URL,
		PollInterval: 5 * time.Millisecond,
	})

	u := ad.BuildAuthURL("st", "chal", "https://app.example.com/api/v1/oauth/tiktok/callback")
	if !strings.Contains(u, "client_key=tt-key-1") || !strings.Contains(u, "video.publish") || strings.Contains(u, "code_challenge") {
		t.Fatalf("unexpected TikTok auth URL: %s", u)
	}

	ctx := context.Background()
	toks, prof, err := ad.ExchangeCode(ctx, "tt-code", "ver", "https://app.example.com/api/v1/oauth/tiktok/callback")
	if err != nil || toks.AccessToken != "tt-acc-1" || prof.Username != "@Raka TikTok" {
		t.Fatalf("ExchangeCode failed: toks=%+v prof=%+v err=%v", toks, prof, err)
	}
	ref, err := ad.RefreshToken(ctx, toks.RefreshToken)
	if err != nil || ref.AccessToken != "tt-acc-2" {
		t.Fatalf("RefreshToken failed: %+v err=%v", ref, err)
	}

	dur := 10000
	acct := accounts.SocialAccount{Platform: "tiktok", ExternalAccountID: "tt_open_1", Username: "@raka.tt", HealthStatus: "active"}
	baseMedia := []validator.MediaInput{{ID: "v1", MediaKind: "video", MimeType: "video/mp4", SizeBytes: 1024 * 1024, DurationMS: &dur, PreviewURL: "https://cdn.example.com/v.mp4"}}

	// 1. Inbox draft
	resInbox, err := ad.Publish(ctx, ref.AccessToken, acct, publisher.PublishRequest{
		PostID:          "p1",
		Caption:         "Inbox test",
		Media:           baseMedia,
		PlatformOptions: json.RawMessage(`{"publish_mode":"inbox_draft"}`),
	})
	if err != nil || resInbox.RemotePostID != "pub_inbox_1" || inboxCalls.Load() != 1 {
		t.Fatalf("inbox publish failed: %+v err=%v", resInbox, err)
	}

	// 2. Direct post with cover timestamp
	resDirect, err := ad.Publish(ctx, ref.AccessToken, acct, publisher.PublishRequest{
		PostID:          "p2",
		Caption:         "Direct test #draftkuy",
		Media:           baseMedia,
		PlatformOptions: json.RawMessage(`{"publish_mode":"direct_post","video_cover_timestamp_ms":4200,"privacy_level":"MUTUAL_FOLLOW_FRIENDS","allow_comment":true,"allow_duet":false,"allow_stitch":true}`),
	})
	if err != nil || resDirect.RemotePostID != "74567890123" || creatorQueryCalls.Load() != 1 || directCalls.Load() != 1 {
		t.Fatalf("direct publish failed: %+v err=%v", resDirect, err)
	}
	pi := lastDirectPayload["post_info"].(map[string]any)
	if int(pi["video_cover_timestamp_ms"].(float64)) != 4200 || pi["privacy_level"] != "MUTUAL_FOLLOW_FRIENDS" || pi["disable_duet"] != true {
		t.Fatalf("unexpected post_info: %+v", pi)
	}

	// 3. Error classification
	failMode.Store("503")
	_, err = ad.Publish(ctx, ref.AccessToken, acct, publisher.PublishRequest{
		PostID: "p3", Caption: "Fail 503", Media: baseMedia,
		PlatformOptions: json.RawMessage(`{"publish_mode":"direct_post","privacy_level":"SELF_ONLY"}`),
	})
	if !publisher.IsTransient(err) {
		t.Fatalf("expected TransientError on 503, got %v", err)
	}
	failMode.Store("400")
	_, err = ad.Publish(ctx, ref.AccessToken, acct, publisher.PublishRequest{
		PostID: "p4", Caption: "Fail 400", Media: baseMedia,
		PlatformOptions: json.RawMessage(`{"publish_mode":"direct_post","privacy_level":"SELF_ONLY"}`),
	})
	var pErr *publisher.PermanentError
	if !errors.As(err, &pErr) || pErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("expected PermanentError 400, got %v", err)
	}
}

func TestTikTokAdapterFileUploadLocalStore(t *testing.T) {
	encKey := []byte("0123456789abcdef0123456789abcdef")
	store, err := storage.NewLocal(t.TempDir(), "https://app.example.com", encKey)
	if err != nil {
		t.Fatalf("NewLocal failed: %v", err)
	}
	videoBytes := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isomdummy-tiktok-video-bytes")
	putRes, err := store.PutStream(context.Background(), "ws1/vid.mp4", "video/mp4", bytes.NewReader(videoBytes), int64(len(videoBytes)))
	if err != nil {
		t.Fatalf("PutStream failed: %v", err)
	}

	var gotInit map[string]any
	var gotPutBytes []byte
	var gotPutCT, gotPutRange, gotPutAuth string
	var srvURL string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/inbox/video/init/":
			_ = json.NewDecoder(r.Body).Decode(&gotInit)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"publish_id":"pub_file_1","upload_url":"` + srvURL + `/upload?upload_token=tok1"},"error":{"code":"ok"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/upload":
			gotPutCT = r.Header.Get("Content-Type")
			gotPutRange = r.Header.Get("Content-Range")
			gotPutAuth = r.Header.Get("Authorization")
			gotPutBytes, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/status/fetch/":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"status":"SEND_TO_USER_INBOX"},"error":{"code":"ok"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	ad := New(Config{
		ClientKey:    "tt-key-1",
		ClientSecret: "tt-sec-1",
		APIBaseURL:   srv.URL,
		Store:        store,
		PollInterval: 5 * time.Millisecond,
	})

	dur := 5000
	acct := accounts.SocialAccount{Platform: "tiktok", ExternalAccountID: "tt_open_1", Username: "@raka.tt", HealthStatus: "active"}
	res, err := ad.Publish(context.Background(), "tt-acc-1", acct, publisher.PublishRequest{
		PostID:  "p-file-1",
		Caption: "File upload test",
		Media: []validator.MediaInput{{
			ID:         "v1",
			MediaKind:  "video",
			MimeType:   "video/mp4",
			SizeBytes:  putRes.SizeBytes,
			DurationMS: &dur,
			StorageKey: putRes.StorageKey,
			PreviewURL: "http://localhost:8080/api/v1/media/v1/file",
		}},
		PlatformOptions: json.RawMessage(`{"publish_mode":"inbox_draft"}`),
	})
	if err != nil {
		t.Fatalf("Publish FILE_UPLOAD failed: %v", err)
	}
	if res.RemotePostID != "pub_file_1" {
		t.Fatalf("unexpected RemotePostID: %s", res.RemotePostID)
	}

	si := gotInit["source_info"].(map[string]any)
	if si["source"] != "FILE_UPLOAD" || int(si["video_size"].(float64)) != len(videoBytes) || int(si["chunk_size"].(float64)) != len(videoBytes) || int(si["total_chunk_count"].(float64)) != 1 {
		t.Fatalf("unexpected source_info: %+v", si)
	}
	wantRange := fmt.Sprintf("bytes 0-%d/%d", len(videoBytes)-1, len(videoBytes))
	if gotPutCT != "video/mp4" || gotPutRange != wantRange || gotPutAuth != "" || !bytes.Equal(gotPutBytes, videoBytes) {
		t.Fatalf("unexpected PUT chunk: ct=%q range=%q (want %q) auth=%q bytesLen=%d (want %d)", gotPutCT, gotPutRange, wantRange, gotPutAuth, len(gotPutBytes), len(videoBytes))
	}
}

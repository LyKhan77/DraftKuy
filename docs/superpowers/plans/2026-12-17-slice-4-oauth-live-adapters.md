# Slice 4 Implementation Plan — OAuth2 PKCE & Live Platform Adapters (`0.4.0`)

**Goal:** Implement real OAuth2 PKCE connection/token-refresh flows, HTTP-mock-verified live publishing adapters for X (v2 Chunked Media + Tweets), Instagram (Instagram Login Graph v27.0 Single/Reels/Carousel), and TikTok (Content Posting API v2 Inbox Draft & Direct Post), 6-hour token health monitoring with 24-hour deduplicated alerts, and the Settings Social Accounts connect/refresh/health UI.

---

## Task 29 Verified Live API Contracts (December 2026 Gate)

### 1. X (Twitter) API v2
- **OAuth2 Authorize:** `https://x.com/i/oauth2/authorize` (`response_type=code`, `code_challenge_method=S256`, scopes: `tweet.read tweet.write users.read media.write offline.access`)
- **OAuth2 Token & Refresh:** `POST https://api.x.com/2/oauth2/token` (`Basic <base64(client_id:client_secret)>`, `application/x-www-form-urlencoded`, `grant_type=authorization_code` + `code_verifier`, or `grant_type=refresh_token`)
- **Profile:** `GET https://api.x.com/2/users/me?user.fields=profile_image_url,name,username`
- **Media Upload v2 Chunked (replaces v1.1):**
  1. `POST https://api.x.com/2/media/upload/initialize` (`total_bytes`, `media_type`, `media_category`: `tweet_image` | `tweet_video`)
  2. `POST https://api.x.com/2/media/upload/{id}/append` (multipart/form-data `segment_index`, `media` up to 5 MB/chunk)
  3. `POST https://api.x.com/2/media/upload/{id}/finalize`
  4. Poll `GET https://api.x.com/2/media/upload?command=STATUS&media_id={id}` until `processing_info.state == "succeeded"`
- **Publish Tweet:** `POST https://api.x.com/2/tweets` (`{"text": "...", "media": {"media_ids": ["..."]}}`)

### 2. Meta Instagram API with Instagram Login (`graph.instagram.com`, Graph `v27.0`)
- **OAuth2 Authorize:** `https://www.instagram.com/oauth/authorize` (scopes: `instagram_business_basic,instagram_business_content_publish`)
- **Short-Lived Token:** `POST https://api.instagram.com/oauth/access_token` (`grant_type=authorization_code`)
- **Long-Lived Token Exchange (~60 days):** `GET https://graph.instagram.com/access_token?grant_type=ig_exchange_token&client_secret=...&access_token=...`
- **Long-Lived Token Refresh:** `GET https://graph.instagram.com/refresh_access_token?grant_type=ig_refresh_token&access_token=...`
- **Profile:** `GET https://graph.instagram.com/v27.0/me?fields=id,username,name,profile_picture_url`
- **Publish Lifecycle:**
  1. **Create Container:** `POST https://graph.instagram.com/v27.0/{ig_user_id}/media`
     - Single Image: `image_url`, `caption`, optional `alt_text`
     - Reels: `media_type=REELS`, `video_url`, `caption`, `share_to_feed`, `cover_url` (when custom cover HTTPS) or `thumb_offset` (ms)
     - Carousel: child containers (`is_carousel_item=true`, `image_url` or `media_type=VIDEO` + `video_url`) -> parent `media_type=CAROUSEL`, `children`, `caption`
  2. **Poll Status:** `GET https://graph.instagram.com/v27.0/{container_id}?fields=status_code,status` until `FINISHED`
  3. **Publish Container:** `POST https://graph.instagram.com/v27.0/{ig_user_id}/media_publish` (`creation_id`)
  4. **Permalink:** `GET https://graph.instagram.com/v27.0/{media_id}?fields=permalink`

### 3. TikTok Content Posting API v2 (`open.tiktokapis.com`)
- **OAuth2 Authorize:** `https://www.tiktok.com/v2/auth/authorize/` (`client_key`, PKCE `S256`, scopes: `user.info.basic,video.upload,video.publish`)
- **Token & Refresh:** `POST https://open.tiktokapis.com/v2/oauth/token/` (`client_key`, `client_secret`, `grant_type=authorization_code` + `code_verifier`, or `grant_type=refresh_token`)
- **Profile:** `GET https://open.tiktokapis.com/v2/user/info/?fields=open_id,avatar_url,display_name,username`
- **Publish Modes:**
  - `inbox_draft`: `POST https://open.tiktokapis.com/v2/post/publish/inbox/video/init/` (`source_info: {source: "PULL_FROM_URL", video_url}`)
  - `direct_post`: `POST https://open.tiktokapis.com/v2/post/publish/creator_info/query/` -> `POST https://open.tiktokapis.com/v2/post/publish/video/init/` (`post_info` with `title`, `privacy_level`, `disable_comment`, `disable_duet`, `disable_stitch`, `video_cover_timestamp_ms`, plus `source_info: {source: "PULL_FROM_URL", video_url}`)
- **Poll Status:** `POST https://open.tiktokapis.com/v2/post/publish/status/fetch/` (`{"publish_id": "..."}`) until `SEND_TO_USER_INBOX` / `PUBLISH_COMPLETE`

---

## Slice 4 Task Checklist
- [x] **Task 29:** Mandatory Dec 2026 live API docs verification (this document)
- [ ] **Task 30:** `internal/oauth` (PKCE S256 + AES-GCM signed state cookie), `internal/config` OAuth env vars, `internal/accounts` OAuth token persistence, HTTP routes (`/oauth/{platform}/start`, `/callback`, `/refresh`)
- [ ] **Task 31:** `internal/publisher/x` live adapter + `httptest.NewServer` test suite
- [ ] **Task 32:** `internal/publisher/instagram` live adapter + `httptest.NewServer` test suite
- [ ] **Task 33:** `internal/publisher/tiktok` live adapter + `httptest.NewServer` test suite
- [ ] **Task 34:** 6h token health maintenance job (`active` -> `expiring_soon` -> `reconnect_required`) + 24h deduplicated alerts + live adapter wiring in `cmd/server/main.go`
- [ ] **Task 35:** Frontend Settings Social Accounts tab (OAuth connect, refresh, health badges, soft-disconnect) + i18n + Vite build + `v0.4.0` release

# DraftKuy — Full Technical Specification (MVP v0.1)

**Tanggal:** 17 Desember 2026  
**Status:** Terkunci (Locked) — Seluruh Keputusan PRD (Q1–Q21) & Technical Grill (`T1`–`T7`) Disetujui  
**Dokumen Rujukan:** [PRD.md](file:///D:/Occupation/Porto/DraftKuy/docs/PRD.md) · [DESIGN.md](file:///D:/Occupation/Porto/DraftKuy/DESIGN.md) · [preview.html](file:///D:/Occupation/Porto/DraftKuy/docs/mockups/preview.html)  
**Stack Terkunci (Rilis Stabil Desember 2026):**
- **Backend:** Go `1.27.5` (`net/http` stdlib routing, `pgx/v5`, `pressly/goose/v3`, `golang.org/x/crypto/argon2`, `golang.org/x/image/webp`, `aws-sdk-go-v2`, `go:embed`)
- **Database:** PostgreSQL `18` (`postgres:18-alpine`)
- **Frontend:** React `19.3.x` + TypeScript + Vite `8.4.x` (`pnpm 12.29.0`) + Tailwind CSS `4.3.x` + `motion/react` + `@tanstack/react-query` + `@dnd-kit` + `react-router-dom`

**Hard Non-Goals (MVP v0.1):**
- Nol integrasi AI atau agregator tren `panggil.net`.
- Nol server-side FFmpeg transcoding/resize video.
- Nol Redis atau message broker eksternal (antrean cukup PostgreSQL `FOR UPDATE SKIP LOCKED`).
- Nol SMTP email notifications (hanya In-App Alert + Telegram Bot / Discord Webhook).
- Nol SaaS billing, kuota paket, atau self-serve signup publik.
- Nol X Threads, Instagram Stories, atau TikTok Photo Mode.

---

## 1. Arsitektur Sistem & Batasan Paket

DraftKuy dibangun sebagai **monolith single-binary** Go (`cmd/server/main.go`) yang membungkus hasil build React SPA (`web/dist`) lewat `go:embed` (`web/embed.go`). Aplikasi berjalan dalam topologi **2 container Docker** (`draftkuy` + `postgres:18-alpine`) di belakang reverse proxy HTTPS (Caddy, Nginx, atau Cloudflare Tunnel).

```text
DraftKuy/
├── cmd/
│   └── server/
│       └── main.go                  # Load config, buka pgxpool, migrate goose, start worker + HTTP server
├── internal/
│   ├── config/                      # Env parsing & validasi fail-fast (DATABASE_URL, 32-byte ENCRYPTION_KEY, S3, OAuth)
│   ├── db/
│   │   ├── db.go                    # pgxpool.Pool + embedded goose runner
│   │   └── migrations/              # 00001..00003 SQL migrations
│   ├── auth/                        # argon2id, AES-256-GCM, token session/invite SHA-256, /setup, RBAC owner/member
│   ├── storage/                     # Interface StorageProvider + local.go (atomic + HMAC signed URL) + s3.go
│   ├── media/                       # Streaming multipart upload, magic-bytes MIME sniff, decode dimensi, 409 lock
│   ├── validator/                   # Validasi murni Go per platform (X, Instagram, TikTok) -> []ValidationIssue
│   ├── posts/                       # Post CRUD (Base Draft + overrides), expected_updated_at lock, Duplicate, Board/Calendar, rollup
│   ├── publisher/                   # Interface PublisherAdapter, TransientError/PermanentError, mock/, x/, instagram/, tiktok/
│   ├── scheduler/                   # Polling loop 30s + wakeCh, SKIP LOCKED claim, worker pool (3), stale-lock recovery, token refresh
│   ├── notifier/                    # Persistensi tabel notifications + async Telegram Bot & Discord Webhook dispatcher
│   └── httpapi/                     # net/http router, middleware chain, structured AppError JSON, export JSON, SPA fallback
├── web/
│   ├── embed.go                     # //go:embed all:dist
│   └── src/
│       ├── styles/                  # tokens.css (DESIGN.md dark default + light Warm Gallery) & index.css
│       ├── i18n/                    # id.json (default), en.json, translator error.code + meta
│       ├── theme/                   # ThemeProvider (dark | light | system)
│       ├── lib/                     # api.ts (fetch + XHR upload progress/abort), date/tz helpers, media helpers
│       ├── hooks/                   # useAuth, useMedia, usePosts, useAccounts, useNotifications
│       ├── components/              # AppShell, Sidebar, Topbar, SplitComposer, LivePreview, VideoCoverScrubber, Modals
│       └── pages/                   # SetupPage, LoginPage, InviteAcceptPage, BoardPage, CalendarPage, ComposerPage, MediaPage, SettingsPage
├── docs/
├── Dockerfile
├── docker-compose.yml
└── .env.example
```

### Kontrak Batasan Modul Backend
1. **`internal/config`**: Membaca `.env`/environment, menormalisasi `APP_URL`, memvalidasi `DATABASE_URL` non-empty serta `ENCRYPTION_KEY` tepat 64 hex chars (32 byte) atau gagal start (fail-fast).
2. **`internal/db`**: Membuka pool koneksi `pgxpool` dan menjalankan migrasi `goose` ter-embed saat startup.
3. **`internal/auth`**: Mengelola `argon2id` (`time=2, memory=64MB, threads=2`), enkripsi `AES-256-GCM`, token opaq SHA-256, `/setup`, `/login`, `/logout`, `/me`, preferensi user (`locale`, `theme`), pengaturan workspace, serta manajemen tim & undangan 48 jam.
4. **`internal/storage`**: Menyediakan `StorageProvider` (`PutStream`, `Open`, `Delete`, `PublicOrSignedURL`) dengan dua driver: `local` (penulisan atomic temp-file + signed URL HMAC + HTTP `Range`) dan `s3` (`aws-sdk-go-v2` streaming multipart + `S3_PUBLIC_BASE_URL` / presigned GET URL).
5. **`internal/media`**: Menangani upload streaming, verifikasi *magic bytes*, decoding dimensi gambar (`image.DecodeConfig` + `golang.org/x/image/webp`), sanitasi metadata video kiriman browser, pembedaan `purpose` (`library` vs `cover`), dan proteksi hapus `409 MEDIA_IN_USE`.
6. **`internal/validator`**: Fungsi murni tanpa efek samping `ValidateDraft(ctx, mode, account, caption, media, options) []ValidationIssue` yang dipakai identik oleh HTTP `/schedule` & `/publish-now`, `mock` adapter, maupun `live` adapter.
7. **`internal/posts`**: CRUD post, `expected_updated_at` optimistic concurrency lock, 1-click Duplicate, query Board & Calendar range, aksi lifecycle (`Schedule`, `Unschedule`, `PublishNow`, `Retry`), serta helper SQL rollup status induk.
8. **`internal/publisher`**: Kontrak `PublisherAdapter` dan tipe error `TransientError` vs `PermanentError` agar scheduler tahu persis kapan retry backoff atau gagal permanen.
9. **`internal/scheduler`**: Background goroutine 30s + wake channel untuk `Publish Now`, transaksi `FOR UPDATE SKIP LOCKED`, worker semaphore maksimal 3 target paralel (timeout 5 menit/target), pemulihan stale lock (`> 10 menit`), backoff `+1m/+5m/+15m`, grace window 2 jam (`missed`), serta job pemeliharaan token setiap 6 jam.
10. **`internal/notifier`**: Menyimpan notifikasi ke DB dan mengirim alert non-blocking via Telegram Bot API (`sendMessage`) atau Discord Webhook (timeout HTTP 10s, retry 2× cepat khusus 5xx).
11. **`internal/httpapi`**: Router `net/http` Go 1.22+ (`METHOD /path/{param}`), rantai middleware `RequestID → Recovery → SecurityHeaders → CSRFOriginCheck → AuthCookie → RequireOwner`, responder JSON terstruktur, endpoint `/api/v1/workspace/export`, dan SPA static fallback.

---

## 2. Skema Database PostgreSQL 18 & Strategi Migrasi

Semua 11 tabel memakai `workspace_id UUID` sejak hari pertama. Migrasi disusun berurutan sesuai ketergantungan *Foreign Key* dalam 3 berkas `goose`:
- **`00001_slice1_auth_workspace.sql`**: `workspaces`, `users`, `sessions`, `invitations` (Slice 1).
- **`00002_slice2_accounts_media_posts.sql`**: `social_accounts`, `media_assets`, `posts`, `post_media`, `post_targets` (Slice 2 — `social_accounts` wajib hadir bersama `post_targets` agar FK `post_targets.social_account_id` langsung valid tanpa placeholder).
- **`00003_slice3_scheduler_alerts.sql`**: kolom webhook pada `workspaces`, tabel `publish_logs`, dan tabel `notifications` (Slice 3).

### 2.1 `internal/db/migrations/00001_slice1_auth_workspace.sql`
```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE workspaces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    default_locale TEXT NOT NULL DEFAULT 'id' CHECK (default_locale IN ('id', 'en')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('owner', 'member')),
    locale TEXT NOT NULL DEFAULT 'id' CHECK (locale IN ('id', 'en')),
    theme TEXT NOT NULL DEFAULT 'dark' CHECK (theme IN ('dark', 'light', 'system')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_workspace ON users(workspace_id);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_sessions_user_expires ON sessions(user_id, expires_at);

CREATE TABLE invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email TEXT NULL,
    role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('member')),
    token_hash BYTEA NOT NULL UNIQUE,
    invited_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    accepted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_invitations_workspace ON invitations(workspace_id);

-- +goose Down
DROP TABLE IF EXISTS invitations;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS workspaces;
```

### 2.2 `internal/db/migrations/00002_slice2_accounts_media_posts.sql`
```sql
-- +goose Up
CREATE TABLE social_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    platform TEXT NOT NULL CHECK (platform IN ('x', 'instagram', 'tiktok')),
    external_account_id TEXT NOT NULL,
    username TEXT NOT NULL,
    display_name TEXT NOT NULL,
    avatar_url TEXT NULL,
    access_token_enc BYTEA NULL,
    refresh_token_enc BYTEA NULL,
    token_expires_at TIMESTAMPTZ NULL,
    health_status TEXT NOT NULL DEFAULT 'active'
        CHECK (health_status IN ('active', 'expiring_soon', 'reconnect_required')),
    last_error TEXT NULL,
    is_mock BOOLEAN NOT NULL DEFAULT FALSE,
    disconnected_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, platform, external_account_id)
);

CREATE INDEX idx_social_accounts_workspace_active
    ON social_accounts(workspace_id, platform)
    WHERE disconnected_at IS NULL;

CREATE TABLE media_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    uploaded_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    purpose TEXT NOT NULL DEFAULT 'library' CHECK (purpose IN ('library', 'cover')),
    storage_driver TEXT NOT NULL CHECK (storage_driver IN ('local', 's3')),
    storage_key TEXT NOT NULL,
    public_url TEXT NULL,
    original_filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    media_kind TEXT NOT NULL CHECK (media_kind IN ('image', 'video')),
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    width INT NULL,
    height INT NULL,
    duration_ms INT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_media_assets_workspace_purpose
    ON media_assets(workspace_id, purpose, created_at DESC);

CREATE TABLE posts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title TEXT NOT NULL DEFAULT '',
    base_caption TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'drafting'
        CHECK (status IN ('idea', 'drafting', 'ready', 'scheduled', 'publishing', 'posted', 'partial_failed', 'failed')),
    scheduled_at TIMESTAMPTZ NULL,
    published_at TIMESTAMPTZ NULL,
    board_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_posts_workspace_status ON posts(workspace_id, status, updated_at DESC, id DESC);
CREATE INDEX idx_posts_workspace_schedule
    ON posts(workspace_id, scheduled_at)
    WHERE scheduled_at IS NOT NULL;

CREATE TABLE post_media (
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media_assets(id) ON DELETE RESTRICT,
    position INT NOT NULL DEFAULT 0,
    alt_text TEXT NULL,
    PRIMARY KEY (post_id, media_id)
);

CREATE TABLE post_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    social_account_id UUID NOT NULL REFERENCES social_accounts(id) ON DELETE RESTRICT,
    caption_override TEXT NULL,
    media_ids_override JSONB NULL,
    platform_options JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'scheduled', 'publishing', 'posted', 'failed', 'missed')),
    attempt_count INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NULL,
    locked_at TIMESTAMPTZ NULL,
    remote_post_id TEXT NULL,
    remote_post_url TEXT NULL,
    last_error_code TEXT NULL,
    last_error_message TEXT NULL,
    posted_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (post_id, social_account_id)
);

CREATE INDEX idx_post_targets_due
    ON post_targets(next_attempt_at)
    WHERE status = 'scheduled' AND next_attempt_at IS NOT NULL;

CREATE INDEX idx_post_targets_locked
    ON post_targets(locked_at)
    WHERE status = 'publishing';

CREATE INDEX idx_post_targets_cover_media
    ON post_targets((platform_options->>'cover_media_id'))
    WHERE platform_options ? 'cover_media_id';

-- +goose Down
DROP TABLE IF EXISTS post_targets;
DROP TABLE IF EXISTS post_media;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS media_assets;
DROP TABLE IF EXISTS social_accounts;
```

### 2.3 `internal/db/migrations/00003_slice3_scheduler_alerts.sql`
```sql
-- +goose Up
ALTER TABLE workspaces
    ADD COLUMN telegram_bot_token_enc BYTEA NULL,
    ADD COLUMN telegram_chat_id TEXT NULL,
    ADD COLUMN discord_webhook_url_enc BYTEA NULL;

CREATE TABLE publish_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    post_target_id UUID NOT NULL REFERENCES post_targets(id) ON DELETE CASCADE,
    attempt_number INT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('success', 'transient_error', 'permanent_error', 'missed', 'stale_recovered')),
    http_status INT NULL,
    error_code TEXT NULL,
    detail TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_publish_logs_target ON publish_logs(post_target_id, created_at DESC);

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('publish_failed', 'missed_schedule', 'token_expiring', 'token_reconnect_required')),
    title_key TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_workspace_unread
    ON notifications(workspace_id, is_read, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS publish_logs;
ALTER TABLE workspaces
    DROP COLUMN IF EXISTS discord_webhook_url_enc,
    DROP COLUMN IF EXISTS telegram_chat_id,
    DROP COLUMN IF EXISTS telegram_bot_token_enc;
```

---

## 3. Storage, Streaming Upload & Strategi Cover Video

### 3.1 Antarmuka `StorageProvider` (`internal/storage`)
```go
type PutResult struct {
    StorageKey string
    PublicURL  string // terisi otomatis jika S3_PUBLIC_BASE_URL dikonfigurasi
    SizeBytes  int64
}

type StorageProvider interface {
    Driver() string // "local" | "s3"
    PutStream(ctx context.Context, key string, contentType string, r io.Reader, sizeHint int64) (PutResult, error)
    Open(ctx context.Context, key string) (io.ReadSeekCloser, os.FileInfo, error) // dipakai local file server & X chunked reader
    Delete(ctx context.Context, key string) error
    PublicOrSignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}
```

### 3.2 Penamaan Key & Streaming Multipart
- **Format `storage_key`:** `<workspace_id>/<yyyy>/<mm>/<uuid>.<ext>` di mana `<ext>` wajib dipetakan dari MIME hasil sniff *magic bytes* (`.jpg`, `.png`, `.webp`, `.mp4`, `.mov`), bukan dari nama file mentah user.
- **Alur Streaming Upload (`POST /api/v1/media/upload`):**
  1. Bungkus `r.Body` dengan `http.MaxBytesReader(w, r.Body, 512<<20)` (batas keras envelope multipart 512 MB).
  2. Gunakan `r.MultipartReader()` (dilarang keras memanggil `r.ParseMultipartForm`).
  3. Baca form field metadata opsional (`purpose`: `library`|`cover`, `width`, `height`, `duration_ms`) yang dikirim sebelum part `file`, atau simpan saat akhir stream.
  4. Untuk part `file`: baca 512 byte awal ke buffer kecil guna deteksi MIME asli:
     - Gambar: `http.DetectContentType` (`image/jpeg`, `image/png`, `image/webp`).
     - Video: deteksi box ISO BMFF `ftyp` pada offset `4..8` untuk membedakan `video/mp4` (`isom`, `iso2`, `mp41`, `mp42`, `avc1`, `M4V `) dan `video/quicktime` (`qt  `).
  5. Tolak segera dengan `415 MEDIA_UNSUPPORTED_MIME` jika bukan 5 MIME resmi.
  6. Terapkan batas ukuran keras sambil streaming: **gambar ≤ 20 MB**, **video ≤ 500 MB** (`limitReader` +1 byte; jika terlewati kembalikan `413 MEDIA_TOO_LARGE` dan batalkan upload / hapus file temp).
  7. Untuk driver `local`, tulis ke file sementara `*.tmp` pada direktori target lalu `os.Rename` atomic setelah sukses + catat ukuran final. Untuk gambar, `image.DecodeConfig` + `webp.DecodeConfig` dieksekusi pada salinan/open file untuk mengisi `width` dan `height` yang akurat. Untuk video, ambil `duration_ms`, `width`, `height` kiriman probe `<video>` browser jika valid (`>= 0`).

### 3.3 Penyajian Media (`GET /media/files/{workspace_id}/{yyyy}/{mm}/{filename}`) & S3
- **Driver `local`:** URL yang dikembalikan API berbentuk `${APP_URL}/media/files/<key>?exp=<unix>&sig=<hex_hmac_sha256>`. Kunci HMAC diturunkan deterministik dari `ENCRYPTION_KEY` memakai `HMAC-SHA256(ENCRYPTION_KEY, "draftkuy-media-signing-v1")` agar tidak perlu secret tambahan dan tetap bekerja meski dipanggil eksternal oleh browser maupun Meta/TikTok (saat `APP_URL` ber-HTTPS publik). Handler wajib menggunakan `http.ServeContent` sehingga header `Accept-Ranges: bytes` (`206 Partial Content`) aktif untuk scrubbing video HTML5 lancar tanpa mengunduh ulang 500 MB. TTL URL default **2 jam**.
- **Driver `s3`:** Jika `S3_PUBLIC_BASE_URL` diisi (mis. domain Cloudflare R2 publik), `PublicOrSignedURL` langsung mengembalikan `${S3_PUBLIC_BASE_URL}/${key}`. Jika kosong, generator membuat S3 Presigned GET URL berumur **2 jam**.

### 3.4 Kontrak Cover Video & Proteksi Hapus `409 MEDIA_IN_USE`
- **X:** Tidak memiliki opsi cover di composer; X menentukan frame cover otomatis saat upload tweet video.
- **Instagram Reels:** `platform_options.cover_mode`:
  - `"frame"` → memakai `thumb_offset_ms` (`int >= 0`) yang dipilih lewat HTML5 `<video>` scrubber di browser.
  - `"custom"` → memakai `cover_media_id` (`UUID` mengarah ke `media_assets` dengan `purpose = 'cover'` dan `media_kind = 'image'`). Aset cover kustom tidak memenuhi grid utama Media Library (`WHERE purpose = 'library'`) agar perpustakaan konten tetap bersih.
- **TikTok:** `platform_options.video_cover_timestamp_ms` (`int >= 0`) yang dipilih lewat HTML5 `<video>` scrubber.
- **Query Proteksi Hapus (`DELETE /api/v1/media/{id}`):** Sebelum menghapus record `media_assets` dan objek di `StorageProvider`, backend memeriksa apakah `$id` terpakai oleh post berstatus `scheduled` atau `publishing` pada **ketiga** titik referensi:
  ```sql
  SELECT DISTINCT p.id, p.title, p.status, p.scheduled_at
  FROM posts p
  LEFT JOIN post_media pm ON pm.post_id = p.id
  LEFT JOIN post_targets pt ON pt.post_id = p.id
  WHERE p.workspace_id = $1
    AND p.status IN ('scheduled', 'publishing')
    AND (
        pm.media_id = $2
        OR pt.media_ids_override @> to_jsonb($2::text)
        OR pt.platform_options->>'cover_media_id' = $2::text
    )
  ORDER BY p.scheduled_at ASC NULLS LAST;
  ```
  Jika menghasilkan minimal 1 baris, kembalikan `409 MEDIA_IN_USE` beserta `meta.posts`.

---

## 4. Skema `platform_options` JSONB & Aturan `ValidateDraft`

### 4.1 Skema `platform_options` per Platform
1. **X (`platform = 'x'`):** `{}` (kosong; caption + media saja).
2. **Instagram (`platform = 'instagram'`):**
```json
{
  "share_to_feed": true,
  "cover_mode": "frame",
  "thumb_offset_ms": 0,
  "cover_media_id": null,
  "alt_texts": {
    "00000000-0000-0000-0000-000000000000": "Deskripsi aksesibilitas gambar"
  }
}
```
3. **TikTok (`platform = 'tiktok'`):**
```json
{
  "publish_mode": "inbox_draft",
  "video_cover_timestamp_ms": 0,
  "privacy_level": "SELF_ONLY",
  "allow_comment": true,
  "allow_duet": true,
  "allow_stitch": true
}
```

### 4.2 Matriks Validasi (`internal/validator`)
Setiap pemanggilan `POST /api/v1/posts/{id}/schedule` dan `POST /api/v1/posts/{id}/publish-now` (serta fungsi pre-flight `ValidateDraft`) mengevaluasi daftar target aktif:
- **Resolusi per target:**
  - `effectiveCaption = coalesce(target.caption_override, post.base_caption)`
  - `effectiveMedia = if target.media_ids_override != null { resolve(media_ids_override) } else { post_media }`
- **Aturan Umum:**
  - Akun target harus `disconnected_at IS NULL` (`VALIDATION_ACCOUNT_DISCONNECTED`).
  - Saat `PUBLISHER_MODE=live`, akun harus berstatus kesehatan selain `reconnect_required` (`VALIDATION_ACCOUNT_RECONNECT_REQUIRED`).
- **Aturan X:**
  - Bobot panjang teks: tiap URL `http(s)://...` dihitung tepat **23 karakter** sesuai aturan `t.co`; total panjang efektif tidak boleh melebihi **280** (`VALIDATION_CAPTION_TOO_LONG`, `meta: { max: 280, actual: N }`).
  - Kombinasi media yang diizinkan: `0` media (teks saja), **1–4 gambar** (`image/jpeg|png|webp`, masing-masing `<= 5 MB`), atau **1 video** (`video/mp4`, `<= 500 MB`). Mencampur gambar + video dalam 1 tweet ditolak (`VALIDATION_MEDIA_MIX_UNSUPPORTED`); jumlah > 4 gambar atau > 1 video ditolak (`VALIDATION_MEDIA_COUNT_EXCEEDED`).
- **Aturan Instagram:**
  - Panjang caption `<= 2200` karakter (`VALIDATION_CAPTION_TOO_LONG`).
  - Wajib minimal **1 media** (`VALIDATION_MEDIA_REQUIRED`).
  - Jika 1 gambar (`<= 8 MB`, JPG/PNG/WebP): mode `Single Image`.
  - Jika 2–10 item (`gambar <= 8 MB` JPG/PNG/WebP atau `video <= 100 MB` MP4/MOV): mode `Carousel`. Lebih dari 10 item ditolak (`VALIDATION_MEDIA_COUNT_EXCEEDED`).
  - Jika 1 video (`<= 300 MB` MP4/MOV): mode `Reels`.
    - Jika `cover_mode == "custom"`, `cover_media_id` wajib UUID gambar valid dalam workspace (`VALIDATION_INVALID_OPTION`).
    - Jika `cover_mode == "frame"`, `thumb_offset_ms >= 0`.
  - Saat `PUBLISHER_MODE=live`, media IG wajib dapat disajikan sebagai URL publik `https://...` (`STORAGE_DRIVER=s3` dengan public/presigned URL atau `APP_URL` bertipe `https://`) (`VALIDATION_PUBLIC_HTTPS_REQUIRED`).
- **Aturan TikTok:**
  - Panjang caption/title `<= 2200` karakter (`VALIDATION_CAPTION_TOO_LONG`).
  - Wajib **tepat 1 video** (`video/mp4` atau `video/quicktime`, `<= 500 MB`). 0 media, gambar, atau >1 video ditolak (`VALIDATION_MEDIA_TYPE_UNSUPPORTED` / `VALIDATION_MEDIA_COUNT_EXCEEDED`).
  - `publish_mode` wajib `"inbox_draft"` atau `"direct_post"`. Jika `"direct_post"`, `privacy_level` wajib salah satu dari `"PUBLIC_TO_EVERYONE"`, `"MUTUAL_FOLLOW_FRIENDS"`, `"SELF_ONLY"` (`VALIDATION_INVALID_OPTION`).
  - `video_cover_timestamp_ms >= 0` (dan jika `duration_ms` diketahui, `<= duration_ms`).

### 4.3 Daftar Resmi `error.code` Validasi & Backend
- `VALIDATION_FAILED` (wrapper HTTP `422` berisi array `issues`)
- `VALIDATION_NO_TARGETS`, `VALIDATION_INVALID_SCHEDULE_TIME`
- `VALIDATION_CAPTION_TOO_LONG`, `VALIDATION_MEDIA_REQUIRED`, `VALIDATION_MEDIA_COUNT_EXCEEDED`, `VALIDATION_MEDIA_MIX_UNSUPPORTED`, `VALIDATION_MEDIA_TOO_LARGE`, `VALIDATION_MEDIA_TYPE_UNSUPPORTED`, `VALIDATION_INVALID_OPTION`, `VALIDATION_PUBLIC_HTTPS_REQUIRED`, `VALIDATION_ACCOUNT_DISCONNECTED`, `VALIDATION_ACCOUNT_RECONNECT_REQUIRED`
- `POST_CONFLICT`, `POST_PUBLISHING_LOCKED`, `POST_ALREADY_POSTED`, `POST_INVALID_STATUS_TRANSITION`, `POST_NOT_SCHEDULED`, `POST_NO_FAILED_TARGETS`
- `MEDIA_IN_USE`, `MEDIA_TOO_LARGE`, `MEDIA_UNSUPPORTED_MIME`
- `ACCOUNT_HAS_ACTIVE_SCHEDULES`, `OAUTH_NOT_CONFIGURED`, `OAUTH_STATE_INVALID`, `PUBLISHER_MOCK_ONLY`
- `SETUP_COMPLETED`, `INVALID_CREDENTIALS`, `RATE_LIMITED`, `FORBIDDEN_OWNER_ONLY`, `INVITE_INVALID_OR_EXPIRED`

---

## 5. Kontrak Lengkap REST API (`/api/v1`)

### 5.1 Envelope Respons & Error Terstruktur
Semua respons sukses mengembalikan JSON payload langsung (`{ ... }` atau `{ "items": [...], "next_cursor": "..." }`). Semua error memakai struktur konsisten agar frontend `i18n` dapat menerjemahkan berbasis `code` + `meta`:
```json
{
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "One or more targets failed platform validation",
    "meta": {},
    "issues": [
      {
        "target_id": "uuid",
        "social_account_id": "uuid",
        "platform": "x",
        "field": "caption",
        "code": "VALIDATION_CAPTION_TOO_LONG",
        "meta": { "max": 280, "actual": 312 }
      }
    ]
  }
}
```

### 5.2 Daftar Endpoint per Kelompok & Slice

| Slice | Method & Path | Akses | Ringkasan Request / Response & Aturan |
| :---: | :--- | :---: | :--- |
| S1 | `GET /healthz` | Publik | Ping Postgres `pgxpool`; `200 { ok: true, db: "ok" }` atau `503`. |
| S1 | `GET /api/v1/setup/status` | Publik | `{ needs_setup: bool }`. |
| S1 | `POST /api/v1/setup` | Publik (0 user) | Buat workspace + Owner pertama; `403 SETUP_COMPLETED` setelah 1 user ada. |
| S1 | `POST /api/v1/auth/login` | Publik (CSRF) | Rate-limit 10/15m IP+email; set cookie `draftkuy_session`. |
| S1 | `POST /api/v1/auth/logout` | Auth | Hapus row session DB & expire cookie. |
| S1 | `GET /api/v1/me` | Auth | Return `{ user, workspace, publisher_mode, storage_driver }`. |
| S1 | `PATCH /api/v1/me/preferences` | Auth | Update `locale` (`id`\|`en`) & `theme` (`dark`\|`light`\|`system`). |
| S1 | `GET /api/v1/workspace` | Auth | Detail workspace; **mask** status token Telegram/Discord (`has_telegram`, `has_discord`, tanpa membocorkan plaintext rahasia). |
| S1 | `PATCH /api/v1/workspace` | Owner | Update `name`, `timezone` (`time.LoadLocation` valid), `default_locale` (+ webhook di Slice 3). |
| S1 | `GET /api/v1/team` | Owner | Daftar anggota workspace + pending invites. |
| S1 | `POST /api/v1/team/invites` | Owner | Buat invite 48h sekali pakai; return `{ invite, invite_url }`. |
| S1 | `DELETE /api/v1/team/invites/{id}` | Owner | Cabut undangan yang belum diterima. |
| S1 | `PATCH /api/v1/team/members/{id}` | Owner | Toggle `is_active` pada member lain (tidak boleh menonaktifkan Owner diri sendiri). |
| S1 | `POST /api/v1/invites/{token}/accept` | Publik (CSRF) | Validasi token SHA-256 & belum expired/accepted → buat `member` + login session. |
| S2 | `GET /api/v1/accounts` | Auth | Daftar `social_accounts` aktif (`disconnected_at IS NULL`, token tidak pernah dikirim ke client). |
| S2 | `POST /api/v1/accounts/mock` | Owner | Khusus `PUBLISHER_MODE=mock` (`403 PUBLISHER_MOCK_ONLY` di `live`). Buat akun uji X/IG/TikTok (`{ platform, username, display_name }`). |
| S2 | `DELETE /api/v1/accounts/{id}` | Owner | Soft-disconnect (`disconnected_at = NOW()`, hapus token). Tolak `409 ACCOUNT_HAS_ACTIVE_SCHEDULES` jika terikat post `scheduled`/`publishing`. |
| S2 | `GET /api/v1/media` | Auth | Cursor pagination `?purpose=library&limit=40&cursor=&kind=`; kembalikan aset + signed/public `preview_url`. |
| S2 | `POST /api/v1/media/upload` | Auth | Streaming multipart (`file`, optional `purpose`, `width`, `height`, `duration_ms`) → `201 MediaAsset`. |
| S2 | `DELETE /api/v1/media/{id}` | Auth | Cek lock 3 titik (`post_media`, `media_ids_override`, `cover_media_id`); `409 MEDIA_IN_USE` atau hapus DB + storage. |
| S2 | `GET /media/files/{path...}` | Signed URL | Validasi HMAC `?exp=&sig=`, serve via `http.ServeContent` dengan dukungan byte `Range`. |
| S2 | `GET /api/v1/posts` | Auth | Mode Board (`?status=&platform=&account_id=&q=&limit=50&cursor=`) **atau** Mode Calendar (`?view=calendar&from=ISO&to=ISO`, max 62 hari, tanpa pagination). |
| S2 | `POST /api/v1/posts` | Auth | Buat draf baru (`idea`/`drafting`/`ready`), lampiran `media_ids`, & array `targets`. |
| S2 | `GET /api/v1/posts/{id}` | Auth | Detail lengkap post, resolved media, semua `post_targets`, + riwayat `publish_logs`. |
| S2 | `PATCH /api/v1/posts/{id}` | Auth | Edit `Base Draft`, `media_ids`, `targets` (beserta `caption_override`, `media_ids_override`, `platform_options`), atau ubah status Kanban (`idea`/`drafting`/`ready`) atau `scheduled_at` saat drag Calendar. Wajib cek `expected_updated_at` (`409 POST_CONFLICT`). Ditolak `409` saat `publishing` atau `posted`. Khusus `partial_failed`/`failed`: hanya target berstatus `failed`/`missed` yang boleh dimodifikasi override-nya. |
| S2 | `DELETE /api/v1/posts/{id}` | Auth | Ditolak `409 POST_PUBLISHING_LOCKED` saat `publishing`; boleh hapus `posted` (arsip lokal saja). |
| S2 | `POST /api/v1/posts/{id}/duplicate` | Auth | Salin `Base Draft`, `post_media`, dan override target menjadi draf baru berstatus `drafting`. |
| S3 | `POST /api/v1/posts/{id}/schedule` | Auth | Terima `{ scheduled_at, expected_updated_at }`; jalankan `ValidateDraft` semua target (`422` jika gagal), set `status='scheduled'`, `next_attempt_at=scheduled_at`. |
| S3 | `POST /api/v1/posts/{id}/unschedule` | Auth | Kembalikan `scheduled` → `ready`, reset `scheduled_at = NULL`, semua target non-`posted` → `pending`. |
| S3 | `POST /api/v1/posts/{id}/publish-now` | Auth | Jalankan `ValidateDraft` (`422` jika gagal), set `scheduled_at = NOW()`, `next_attempt_at = NOW()`, status `scheduled`, dan ping `scheduler.Wake()`. |
| S3 | `POST /api/v1/posts/{id}/retry` | Auth | Hanya untuk `partial_failed`/`failed`. Validasi ulang target berstatus `failed`/`missed`, set `status='scheduled'`, `attempt_count=0`, `next_attempt_at=NOW()`, dan ping `scheduler.Wake()`. Target `posted` tetap tersentuh nol! |
| S3 | `GET /api/v1/notifications` | Auth | Cursor pagination `?limit=30&cursor=` + `unread_count`. |
| S3 | `POST /api/v1/notifications/read-all` | Auth | Tandai seluruh notifikasi workspace `is_read = TRUE`. |
| S3 | `POST /api/v1/workspace/test-webhook` | Owner | Kirim pesan uji ke Telegram Bot dan/atau Discord Webhook yang tersimpan atau di body request. |
| S4 | `GET /api/v1/oauth/{platform}/start` | Owner | Redirect ke URL otorisasi provider + set signed cookie state/PKCE. |
| S4 | `GET /api/v1/oauth/{platform}/callback` | Owner/State | Verifikasi state cookie, tukar code → TokenSet, enkripsi `AES-256-GCM`, upsert `social_accounts`. |
| S4 | `POST /api/v1/accounts/{id}/refresh` | Owner | Trigger manual refresh token & perbarui `health_status`. |
| S5 | `GET /api/v1/workspace/export` | Auth | Stream/return JSON backup lengkap workspace (`posts`, `post_targets`, `publish_logs`, metadata `media_assets` & `social_accounts` tanpa token rahasia). |

---

## 6. Scheduler Worker, Konkurensi, Rollup Status & Notifikasi

### 6.1 Siklus Worker (`internal/scheduler`)
- **Tick & Wake-up:** Loop utama menunggu `30s` `time.Ticker` ATAU `wakeCh` (channel buffered ukuran 1 yang menerima sinyal non-blocking saat `/publish-now` atau `/retry` dipanggil) ATAU `ctx.Done()` untuk *graceful shutdown*.
- **Atomic Claim (`FOR UPDATE SKIP LOCKED`):**
  1. Hitung kapasitas slot bebas dari semaphore concurrency (`maxConcurrent = 3`). Jika 0, tunda sampai slot bebas.
  2. Dalam transaksi DB singkat:
     - Langkah A (Grace Window 2 jam): Target dengan `status = 'scheduled'`, `attempt_count = 0`, dan `next_attempt_at <= NOW() - INTERVAL '2 hours'` langsung diubah ke `status = 'missed'`, `last_error_code = 'MISSED_GRACE_WINDOW'`, catat log `missed`, roll up induk post, dan kirim alert `missed_schedule`.
     - Langkah B (Claim Due Targets): Pilih maksimal `availableSlots` baris dengan `status = 'scheduled' AND next_attempt_at <= NOW()` memakai `ORDER BY next_attempt_at ASC FOR UPDATE SKIP LOCKED`. Pastikan `remote_post_id IS NULL`. Ubah menjadi `status = 'publishing'`, `locked_at = NOW()`. Roll up status induk `posts.status = 'publishing'`.
  3. Commit transaksi, lalu jalankan masing-masing target dalam goroutine bounded semaphore dengan `context.WithTimeout(workerCtx, 5*time.Minute)`.

### 6.2 Pemulihan *Stale Lock* & Kebijakan Retry
- **Stale Lock Sweep (dijalankan saat startup dan tiap 5 menit):** Target berstatus `publishing` dengan `locked_at < NOW() - INTERVAL '10 minutes'` ditandai `status = 'failed'`, `last_error_code = 'STALE_PUBLISH_LOCK'`, `locked_at = NULL`, dicatat sebagai `outcome = 'stale_recovered'` di `publish_logs`, lalu di-roll up dan dikirim alert `publish_failed`. **Penting:** Sistem tidak pernah otomatis me-republish target yang hang di tengah request eksternal tanpa kepastian agar menjamin **0 double-post**; user memutuskan sendiri klik **Retry Failed Targets** setelah mengecek akun sosmednya.
- **Retry Backoff:**
  - `TransientError` (HTTP `429`, `5xx`, network timeout) dan `attempt_count < 3`: `newAttempt = attempt_count + 1`; jadwal berikut memakai offset **`[1 menit, 5 menit, 15 menit]`** (`backoff[newAttempt-1]`). Status target kembali `scheduled`, `locked_at = NULL`, `next_attempt_at = NOW() + backoff`.
  - `PermanentError` (HTTP `400`, `401`, `403`, payload/media ditolak) ATAU `attempt_count + 1 >= 3`: status target menjadi `failed`, `locked_at = NULL`, catat `publish_logs`, dan kirim alert `publish_failed`.

### 6.3 Aturan Rollup Status Induk (`posts.status`)
Dihitung secara deterministik di dalam transaksi DB setiap kali `post_targets` berubah:
1. Jika ada target berstatus `publishing` → `posts.status = 'publishing'`.
2. Else jika ada target berstatus `scheduled` → `posts.status = 'scheduled'`.
3. Else jika semua target berstatus `posted` (minimal 1) → `posts.status = 'posted'` (`published_at = COALESCE(published_at, NOW())`).
4. Else jika ada ≥ 1 target `posted` dan sisanya `failed`/`missed` → `posts.status = 'partial_failed'`.
5. Else jika semua target `failed`/`missed` → `posts.status = 'failed'`.
*(Jika tidak ada target yang sedang/pernah masuk siklus publish — misal hasil Unschedule — status tetap di domain draf `idea`/`drafting`/`ready`.)*

### 6.4 Pemeliharaan Token Harian & Format Alert Webhook
- **Token Health Job (setiap 6 jam):** Memindai `social_accounts` dengan `disconnected_at IS NULL AND is_mock = FALSE AND token_expires_at IS NOT NULL`. Jika `token_expires_at <= NOW() + INTERVAL '7 days'`, coba panggil `adapter.RefreshToken`. Jika gagal atau tidak memiliki refresh token (seperti Instagram long-lived token bila gagal refresh), set `health_status = 'expiring_soon'` (atau `'reconnect_required'` bila sudah lewat `NOW()`), lalu buat notifikasi `token_expiring` / `token_reconnect_required` (dengan deduplikasi maksimal 1 notifikasi per akun per 24 jam).
- **Telegram & Discord Payload:**
  - **Telegram (`POST https://api.telegram.org/bot<token>/sendMessage`):** teks terformat rapi berisi nama workspace, jenis insiden (`Gagal Tayang` / `Jadwal Terlewat` / `Token Hampir Expired`), judul draf, `@username` platform, `error_code`, dan tautan `${APP_URL}/composer/${post_id}`.
  - **Discord (`POST <webhook_url>`):** JSON payload `embeds` dengan warna status merah-pink (`#FF5C93`) / amber (`#F5B942`), field ringkas yang sama, dan tautan langsung.

---

## 7. Kontrak OAuth2 & Platform Adapter (`internal/publisher`)

### 7.1 Kontrak Antarmuka Adapter
```go
type PublishResult struct {
    RemotePostID  string
    RemotePostURL string
}

type PublisherAdapter interface {
    Platform() string
    BuildAuthURL(state, codeChallenge, redirectURI string) string
    ExchangeCode(ctx context.Context, code, codeVerifier, redirectURI string) (TokenSet, AccountProfile, error)
    RefreshToken(ctx context.Context, refreshToken string) (TokenSet, error)
    ValidateDraft(ctx context.Context, account SocialAccount, caption string, media []MediaAsset, options json.RawMessage) []ValidationIssue
    Publish(ctx context.Context, accessToken string, account SocialAccount, req PublishRequest) (PublishResult, error)
}
```

### 7.2 Alur OAuth2 Self-Hosted
1. User `Owner` klik *Hubungkan Akun* → browser menavigasi penuh ke `GET /api/v1/oauth/{platform}/start`.
2. Backend memeriksa `.env` kredensial platform tersedia (`422 OAUTH_NOT_CONFIGURED` redirect ke `/settings?error=oauth_not_configured` jika kosong), membangkitkan `state` (32 byte acak) dan PKCE `code_verifier`/`code_challenge` (`S256`), mengenkripsi keduanya dalam cookie `HttpOnly` berumur **10 menit** (`draftkuy_oauth_state`), lalu me-redirect ke endpoint OAuth provider (`redirect_uri = ${APP_URL}/api/v1/oauth/{platform}/callback`).
3. Callback memvalidasi session user aktif (atau binding `user_id` di encrypted cookie bila diperlukan), memverifikasi kecocokan `state`, menukar `code` menjadi `TokenSet` + profil akun, mengenkripsi token memakai `AES-256-GCM`, melakukan `UPSERT` ke `social_accounts` (mengosongkan `disconnected_at = NULL`, mereset `health_status = 'active'`), menghapus cookie state, dan mengarahkan ke `/settings?tab=accounts&connected={platform}`.

### 7.3 Gate Verifikasi Dokumentasi Live Sebelum Slice 4
Sebelum kode adapter live di `internal/publisher/{x,instagram,tiktok}` ditulis pada awal **Slice 4**, implementor **wajib memverifikasi ulang** dokumentasi resmi developer portal per Desember 2026 untuk:
1. **X API v2:** Endpoint upload media v2 terkini (init/append/finalize & chunk size) serta `POST /2/tweets` payload + header auth `OAuth 2.0` PKCE scope `tweet.read tweet.write users.read offline.access`.
2. **Meta Instagram API:** Jalur resmi *Instagram API with Instagram Login* vs *Facebook Login* (versi Graph API aktif, endpoint `/{ig-user-id}/media`, polling status container `FINISHED`, parameter `thumb_offset` vs `cover_url`, dan `/{ig-user-id}/media_publish`).
3. **TikTok Content Posting API v2:** Endpoint `/v2/post/publish/creator_info/query/`, `/v2/post/publish/inbox/video/init/`, `/v2/post/publish/video/init/`, serta `/v2/post/publish/status/fetch/`.

### 7.4 Kontrak `PUBLISHER_MODE=mock`
- Mengeksekusi `validator.ValidateDraft` yang sama persis dengan mode produksi.
- Membaca marker deterministik dalam `caption` atau `title` draf untuk kebutuhan uji otomatis & E2E:
  - `[MOCK_TRANSIENT]` → kembalikan `*TransientError{HTTPStatus: 429, Code: "MOCK_RATE_LIMIT"}`.
  - `[MOCK_PERMANENT]` → kembalikan `*PermanentError{HTTPStatus: 400, Code: "MOCK_REJECTED_CONTENT"}`.
  - `[MOCK_DELAY_3S]` → tidur `3s` (menghormati `ctx.Done()`) sebelum sukses agar penguncian state `publishing` teruji di UI & integrasi.
  - Default → sukses instan mengembalikan `remote_post_id = "mock_<platform>_<uuid>"` dan URL tiruan.

---

## 8. Arsitektur Frontend & Kontrak UX (`DESIGN.md`)

- **Sistem Token & Visual (`DESIGN.md`):**
  - Default tema `dark` (`#101012` canvas, `#000000` outer frame, `#18181B` surface, `#F5F3EE` warm ivory ink/pill) + adaptasi `light` (*Warm Gallery*: `#FAF9F6` canvas, `#ECEAE4` outer frame, `#FFFFFF` surface, `#141416` charcoal ink/pill, aura opacity `0.09`).
  - Tipografi: `Instrument Serif` (khusus display headline & angka metrik besar `>= 24px`, tidak pernah bold, tidak pernah di tombol), `Inter Tight` (seluruh UI & tombol), `JetBrains Mono` (jam tayang, counter karakter, log kode).
  - Bentuk & Elevasi: tombol dan badge navigasi `rounded-full`; kartu draf dan panel composer `rounded-lg`/`rounded-xl` dengan border `1px` `--color-hairline` tanpa *box-shadow*; tombol CTA tunggal **"Buat Draf" / "New Draft"** yang boleh memakai gradien `#FF4D8D → #FF7A33`.
- **Upload Streaming dengan Progress & Abort:** Khusus `POST /api/v1/media/upload`, helper `uploadMediaWithProgress()` menggunakan `XMLHttpRequest` agar event `xhr.upload.onprogress` menghasilkan persentase real-time (`0–100%`) dan fungsi `abort()` untuk upload video hingga 500 MB. Sebelum upload video dikirim, browser melakukan probe singkat `<video preload="metadata">` untuk membaca `duration_ms`, `width`, dan `height`.
- **Video Cover Scrubber:** Komponen di Composer mengambil URL video lokal (object URL / signed URL dengan HTTP `Range`), merender HTML5 `<video>` + range slider milidetik, dan menulis langsung ke `thumb_offset_ms` (IG Reels) atau `video_cover_timestamp_ms` (TikTok). Khusus IG Reels tersedia switcher `Frame Video | Upload Cover` yang mengunggah gambar ke `POST /api/v1/media/upload?purpose=cover`.
- **Drag-and-Drop Optimistic + Rollback:** Board Kanban & Calendar memakai `@dnd-kit`. Saat user menjatuhkan kartu, cache TanStack Query diperbarui secara optimistic (dengan `expected_updated_at`), dan otomatis melakukan rollback + menampilkan banner/toast i18n jika server menolak (`409` atau `422`). Di layar `< 820px`, drag sentuh dimatikan dan digantikan dropdown status / *date-time picker*.
- **Lokalisasi (`id` Default, `en`):** Kamus statis `src/i18n/id.json` & `src/i18n/en.json` wajib memiliki paritas key 100%, ditambah peta penerjemah `error.code` + interpolasi parameter `meta` dari API.
- **Animasi:** Seluruh aplikasi dibungkus `<MotionConfig reducedMotion="user">`; transisi route/tab `120–180ms` (`cubic-bezier(0.22, 1, 0.36, 1)`), indikator tab memakai `layoutId`, dan penekanan tombol `scale(0.98)`.

---

## 9. Peta 5 Vertical Slice, Gerbang Testing & Catatan Lingkungan

| Slice | Cakupan Deliverable | Migrasi & Rencana (`docs/superpowers/plans/`) | Gerbang Verifikasi Otomatis |
| :---: | :--- | :--- | :--- |
| **Slice 1** | Bootstrap Go + React/Vite/Tailwind, Postgres 18 Docker Compose, Config fail-fast, Auth `argon2id` + session cookie, `/setup`, Invite 48h, RBAC, CSRF + Rate Limit, `DESIGN.md` App Shell, Dark/Light, ID/EN, Settings | `00001_slice1_auth_workspace.sql`<br>`slice-1-foundation-auth-shell.md` *(konsolidasi dari draft awal)* | `go test -race ./internal/config ./internal/db ./internal/auth ./internal/httpapi` (termasuk Postgres 18 integration test) & `pnpm --dir web run build` |
| **Slice 2** | `StorageProvider` (`local` + `s3`), streaming upload + magic-bytes + `409` lock 3 titik + signed Range URL, Mock account helper, `validator`, Post CRUD + `expected_updated_at` lock + Duplicate, Media Library UI, Board (Kanban/List), Split-View Composer + Live Preview + Video Cover Scrubber | `00002_slice2_accounts_media_posts.sql`<br>`slice-2-media-composer-board.md` | `go test -race ./internal/storage ./internal/media ./internal/validator ./internal/posts` + Postgres 18 `409` lock & optimistic conflict test + `web` build & vitest |
| **Slice 3** | Content Calendar (Bulan/Minggu + drag-drop + Detail Drawer), Scheduler Worker (`SKIP LOCKED`, concurrency 3, stale recovery 10m, retry backoff `+1m/+5m/+15m`, grace window 2h, `Publish Now`), `Mock` publisher, In-App Alert + Telegram/Discord Webhooks | `00003_slice3_scheduler_alerts.sql`<br>`slice-3-calendar-scheduler-alerts.md` | `go test -race ./internal/scheduler ./internal/publisher/mock ./internal/notifier` (uji multi-goroutine `SKIP LOCKED` 0 double-post & partial failure) + `web` build |
| **Slice 4** | OAuth2 + PKCE untuk X, Instagram, TikTok, auto-refresh job 6 jam + H-7 alert, Live adapters `x/`, `instagram/`, `tiktok/` + final platform validators | — *(pakai `social_accounts` dari `00002`)*<br>`slice-4-social-oauth-adapters.md` | Cek docs live API X/Meta/TikTok + `httptest.NewServer` test suites lengkap per adapter + `go test -race ./...` |
| **Slice 5** | Export JSON backup, security audit (CSRF, non-root, CSP/headers), multi-stage single-binary `Dockerfile`, 2-container `docker-compose.yml`, E2E Docker Compose smoke test (`PUBLISHER_MODE=mock`), `README.md` | —<br>`slice-5-hardening-export-docker.md` | `docker compose up -d --build` + script smoke test E2E end-to-end (`/setup` → upload → compose → schedule/publish-now → retry → export JSON) |

**Catatan Lingkungan Pengembangan Lokal (Windows PowerShell 5.1):**
- Seluruh skrip dan perintah plan menggunakan sintaks PowerShell (`;` alih-alih `&&` dan `||`).
- Jika stream IPv6 pada jaringan lokal menghambat unduhan modul Go atau paket npm/pnpm, ekspor `$env:NODE_OPTIONS="--dns-result-order=ipv4first"` atau gunakan `curl.exe -4`. Di dalam `Dockerfile`, image base dipin (`node:26-alpine`, `golang:1.27.5-alpine`, `alpine`) agar tidak bergantung pada unduhan toolchain runtime.

---

## 10. Keputusan Teknis Terkunci (Hasil Technical Grilling `T1`–`T7`)

Seluruh 7 keputusan teknis arsitektural berikut (`T1`–`T7`) telah disetujui pada **17 Desember 2026** dan terkunci dalam spesifikasi ini:

| ID | Topik Teknis | Keputusan Terkunci | Status |
| :---: | :--- | :--- | :---: |
| **T1** | Konkurensi edit draf bersamaan oleh tim | Optimistic lock via `expected_updated_at` → `409 POST_CONFLICT` saat bentrok | `LOCKED` |
| **T2** | Strategi URL media lokal & S3/R2 | Local pakai HMAC-signed URL (TTL 2h) + HTTP `Range`; S3 pakai `S3_PUBLIC_BASE_URL` atau Presigned URL (TTL 2h) | `LOCKED` |
| **T3** | Penyimpanan Custom Cover Reels & proteksi hapus | Tabel `media_assets` bertanda `purpose = 'library' \| 'cover'` + `cover_media_id` ikut dicek pada query `409 MEDIA_IN_USE` | `LOCKED` |
| **T4** | Perilaku Putuskan Koneksi Akun Sosmed (*Disconnect*) | Soft-disconnect (`disconnected_at = NOW()` + hapus token), ditolak `409` jika ada jadwal `scheduled`/`publishing` agar arsip `posted` aman | `LOCKED` |
| **T5** | Kapasitas & timeout Scheduler Worker | Batas 3 target paralel per node, timeout 5 menit/target, stale-lock recovery 10 menit menjadi `failed` (0 auto-republish) | `LOCKED` |
| **T6** | Struktur 3 migrasi Goose & endpoint akun mock | `00002` menyatukan `social_accounts` + endpoint owner-only `POST /api/v1/accounts/mock` khusus `PUBLISHER_MODE=mock`; 5 plan dikonsolidasi ke `docs/superpowers/plans/` | `LOCKED` |
| **T7** | Upload progress 500 MB & strategi pagination API | `XMLHttpRequest` khusus upload media (progress + abort); Cursor pagination di Board/Media/Alerts; Range query maks 62 hari di Calendar | `LOCKED` |

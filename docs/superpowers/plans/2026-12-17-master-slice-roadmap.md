# DraftKuy — Master 5-Slice Implementation Roadmap

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement each slice plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun DraftKuy MVP v0.1 secara bertahap lewat 5 *vertical slice* yang masing-masing menghasilkan software fungsional, teruji TDD, dan dapat diverifikasi end-to-end sesuai [2026-12-17-draftkuy-full-spec.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md).

**Architecture:** Monolith single-binary Go `1.27.5` (`net/http`, `pgx/v5`, `goose`, `go:embed`) + PostgreSQL `18` + React `19.3`/Vite `8.4`/Tailwind `4.3`/`motion/react` (`DESIGN.md` Dark default + Light *Warm Gallery*).

**Tech Stack:** Go `1.27.5`, PostgreSQL `18` (`postgres:18-alpine`), React `19.3.x`, TypeScript, Vite `8.4.x` (`pnpm 12.29.0`), Tailwind CSS `4.3.x`, `motion/react`, `@tanstack/react-query`, `@dnd-kit`.

---

## Disiplin Plan Bertahap (*Just-In-Time Detailed Plans*)

* **Slice 1** sudah memiliki rencana TDD detail tingkat baris kode yang siap dieksekusi di [2026-12-17-slice-1-foundation-auth-shell.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/plans/2026-12-17-slice-1-foundation-auth-shell.md).
* Rencana TDD detail (*bite-sized tasks*) untuk **Slice 2 hingga Slice 5** ditulis tepat sebelum masing-masing slice mulai dieksekusi. Pendekatan ini mencegah *plan drift* dengan memastikan setiap snippet dan tipe merujuk kode aktual hasil slice sebelumnya serta mematuhi gerbang wajib verifikasi dokumentasi live X/Meta/TikTok sebelum Slice 4.

---

## Slice 1 — Foundation, Auth, RBAC & `DESIGN.md` App Shell

* **Status Plan:** **READY** → [2026-12-17-slice-1-foundation-auth-shell.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/plans/2026-12-17-slice-1-foundation-auth-shell.md)
* **Migrasi DB:** `00001_slice1_auth_workspace.sql` (`workspaces`, `users`, `sessions`, `invitations`)
* **Scope File Map:** `.gitignore`, `.env.example`, `docker-compose.yml`, `go.mod`, `internal/config/`, `internal/db/`, `internal/auth/`, `internal/httpapi/`, `web/embed.go`, `cmd/server/main.go`, serta SPA shell `web/src/` (`tokens.css` Dark/Light, `id.json`/`en.json`, `SetupPage`, `LoginPage`, `InviteAcceptPage`, `AppShell`, `SettingsPage`).
* **Tasks (1–10):**
  - Task 1: Project Bootstrap, Git Init, Docker Compose (PostgreSQL 18) & Fail-Fast Config
  - Task 2: PostgreSQL 18 Pool & Embedded `goose` SQL Migrations (`00001`)
  - Task 3: Crypto Primitives (`argon2id`, `AES-256-GCM`, Random Opaque Tokens)
  - Task 4: Auth, Initial Setup (`/setup`), 48h Single-Use Invites & Team Service
  - Task 5: Security Middleware (Auth Cookie, RBAC `RequireOwner`, CSRF Origin, Login Rate Limiter)
  - Task 6: HTTP API Handlers (`/healthz`, Setup, Auth, Preferences, Workspace, Team) & Server Entrypoint
  - Task 7: Frontend Scaffold (`web/`), `DESIGN.md` Tokens & i18n (`id` Default + `en`)
  - Task 8: Frontend Auth Pages (`/setup`, `/login`, `/invite/:token`) & Session Router
  - Task 9: App Shell (`DESIGN.md` 248px Collapsible Sidebar + Topbar) & Working Settings Page
  - Task 10: End-to-End Slice 1 Verification & Single-Binary Smoke Test
* **Gerbang Verifikasi Slice 1:**
  ```powershell
  $env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
  go test -race ./internal/config ./internal/db ./internal/auth ./internal/httpapi -v
  pnpm --dir web run build
  ```

---

## Slice 2 — Media Library, Post CRUD, Board & Split-View Composer

* **File Plan Target:** `docs/superpowers/plans/slice-2-media-composer-board.md`
* **Migrasi DB:** `00002_slice2_accounts_media_posts.sql` (`social_accounts`, `media_assets`, `posts`, `post_media`, `post_targets`)
* **Scope File Map:** `internal/storage/` (`provider.go`, `local.go`, `s3.go`), `internal/media/` (`service.go`, `upload.go`), `internal/validator/` (`validator.go`), `internal/posts/` (`service.go`, `accounts.go`), `internal/httpapi/` (`media_handlers.go`, `post_handlers.go`, `account_handlers.go`), `web/src/pages/` (`MediaPage.tsx`, `BoardPage.tsx`, `ComposerPage.tsx`), `web/src/components/` (`SplitComposer.tsx`, `LivePreview.tsx`, `VideoCoverScrubber.tsx`, `UploadDropzone.tsx`).
* **Tasks (11–20):**
  - Task 11: Migrasi `00002_slice2_accounts_media_posts.sql` (`social_accounts` dengan `is_mock` & `disconnected_at`, `media_assets` dengan `purpose`, `posts`, `post_media`, `post_targets` + indexes termasuk `idx_post_targets_cover_media`).
  - Task 12: `internal/storage` (`StorageProvider` interface; `local.go` atomic `*.tmp` rename + HMAC-signed URL 2h + HTTP `Range`; `s3.go` `aws-sdk-go-v2` streaming multipart + `S3_PUBLIC_BASE_URL` / presigned GET URL).
  - Task 13: `internal/media` (streaming `MultipartReader`, magic-bytes MIME sniff gambar + ISO BMFF `ftyp` MP4/MOV, batas 20 MB/500 MB, `image.DecodeConfig` + `webp`, `purpose=library|cover`, dan query proteksi hapus 3 titik `409 MEDIA_IN_USE`).
  - Task 14: Social Accounts API (`GET /api/v1/accounts`, `DELETE /api/v1/accounts/{id}` soft-disconnect + `409 ACCOUNT_HAS_ACTIVE_SCHEDULES`, `POST /api/v1/accounts/mock` khusus `PUBLISHER_MODE=mock`).
  - Task 15: `internal/validator` (pure-Go `ValidateDraft` untuk X 280+`t.co`, IG Single/Carousel/Reels + `cover_mode` + HTTPS check, TikTok 1 video + `publish_mode`/`privacy_level` + `video_cover_timestamp_ms`, disertai unit test menyeluruh).
  - Task 16: `internal/posts` (CRUD `Base Draft` + `post_media` + `post_targets` overrides, `expected_updated_at` → `409 POST_CONFLICT`, 1-klik Duplicate, cursor pagination Board/List + Calendar range query max 62 hari, guard status `publishing`/`posted`).
  - Task 17: HTTP handlers untuk `/media`, `/media/files/*`, `/accounts`, `/posts` + Postgres 18 integration tests (`409 MEDIA_IN_USE` via `cover_media_id`/`media_ids_override`, `409 POST_CONFLICT`, `409 POST_PUBLISHING_LOCKED`).
  - Task 18: Frontend Media Library (`/media`) dengan `XHR` progress/abort (`0–100%`), HTML5 `<video preload="metadata">` probe (`duration_ms`, `width`, `height`), dan modal daftar jadwal pemblokir saat `409 MEDIA_IN_USE`.
  - Task 19: Frontend Draft Board (`/board`: Kanban 5 kolom + List toggle, filter platform/cari, `@dnd-kit` optimistic drag-drop + rollback, fallback mobile `<820px`) serta panel Mock Accounts di Settings saat `PUBLISHER_MODE=mock`.
  - Task 20: Frontend Split-View Composer (`/composer`, `/composer/:id`) berisi `Base Draft`, tab override per target + *"Reset ke Base Draft"*, form adaptif IG/TikTok, `VideoCoverScrubber` + uploader Custom Cover Reels, Live Generic Preview (rasio `1:1`/`4:5`/`9:16`/`16:9`), dan konfirmasi Batal/Hapus.
* **Gerbang Verifikasi Slice 2:**
  ```powershell
  go test -race ./internal/storage ./internal/media ./internal/validator ./internal/posts ./internal/httpapi -v
  pnpm --dir web run test; pnpm --dir web run build
  ```

---

## Slice 3 — Content Calendar, Scheduler Worker, Mock Publisher & Alerts

* **File Plan Target:** `docs/superpowers/plans/slice-3-calendar-scheduler-alerts.md`
* **Migrasi DB:** `00003_slice3_scheduler_alerts.sql` (kolom Telegram/Discord di `workspaces`, tabel `publish_logs`, tabel `notifications`)
* **Scope File Map:** `internal/publisher/` (`adapter.go`, `mock/mock.go`), `internal/notifier/` (`service.go`, `telegram.go`, `discord.go`), `internal/scheduler/` (`worker.go`, `claim.go`, `rollup.go`), `internal/httpapi/` (`schedule_handlers.go`, `notification_handlers.go`), `web/src/pages/` (`CalendarPage.tsx`), `web/src/components/` (`CalendarGrid.tsx`, `ScheduleDrawer.tsx`, `NotificationBell.tsx`).
* **Tasks (21–28):**
  - Task 21: Migrasi `00003_slice3_scheduler_alerts.sql` (`telegram_bot_token_enc`, `telegram_chat_id`, `discord_webhook_url_enc`, `publish_logs`, `notifications`).
  - Task 22: Kontrak `PublisherAdapter` (`TransientError` vs `PermanentError`) & `internal/publisher/mock` (menjalankan `validator.ValidateDraft` + penanda `[MOCK_TRANSIENT]`, `[MOCK_PERMANENT]`, `[MOCK_DELAY_3S]`).
  - Task 23: `internal/posts` aksi penjadwalan (`Schedule`, `Unschedule`, `PublishNow`, `Retry` dengan idempotensi `remote_post_id` + SQL transaksi rollup status induk).
  - Task 24: `internal/notifier` (persistensi notifikasi DB, pengirim non-blocking Telegram Bot API & Discord Webhook timeout 10s + retry 2× 5xx, handler `/notifications`, `/notifications/read-all`, `POST /workspace/test-webhook`).
  - Task 25: `internal/scheduler` (ticker 30s + `wakeCh`, klaim `FOR UPDATE SKIP LOCKED`, semaphore 3 paralel, timeout 5 menit/target, recovery stale-lock `>10 menit` ke `failed`, backoff `+1m/+5m/+15m`, grace window 2 jam → `missed`).
  - Task 26: Integration test Postgres 18 (`go test -race` multi-goroutine `SKIP LOCKED` membuktikan **0 double-post**, rollup `partial_failed`, retry melompati target `posted`, grace window `missed`).
  - Task 27: Frontend Content Calendar (`/calendar`: Bulan & Minggu sesuai timezone workspace, `@dnd-kit` drag-drop, fallback mobile `<820px` date-time picker, Slide-Over Detail Drawer dengan rincian per target, **Retry Failed Targets**, **Batalkan Jadwal**, **Hapus**).
  - Task 28: Frontend Notification Center (lonceng topbar dengan badge unread + mark all read) & Settings tab Notifikasi Webhook (Telegram/Discord + tombol Uji Kirim).
* **Gerbang Verifikasi Slice 3:**
  ```powershell
  go test -race ./internal/publisher/... ./internal/notifier ./internal/scheduler ./internal/posts -v
  pnpm --dir web run test; pnpm --dir web run build
  ```

---

## Slice 4 — Live OAuth2 & X / Instagram / TikTok Adapters

* **File Plan Target:** `docs/superpowers/plans/slice-4-social-oauth-adapters.md`
* **Migrasi DB:** Tidak ada migrasi baru (menggunakan `social_accounts` dari `00002`).
* **Scope File Map:** `internal/httpapi/oauth_handlers.go`, `internal/publisher/x/`, `internal/publisher/instagram/`, `internal/publisher/tiktok/`, `internal/scheduler/token_refresh.go`, serta pembaruan tab Akun Sosmed di `web/src/pages/SettingsPage.tsx`.
* **Tasks (29–35):**
  - **Task 29 (Mandatory Pre-Code Gate):** Verifikasi dokumentasi developer resmi Desember 2026 untuk X API v2 chunked media upload, Meta Instagram Login/Graph API & parameter cover Reels, serta TikTok Content Posting API v2 sebelum menulis kode adapter.
  - Task 30: Handler OAuth2 PKCE + signed `HttpOnly` cookie state (`GET /oauth/{platform}/start`, `/callback`, `POST /accounts/{id}/refresh`) dengan enkripsi token `AES-256-GCM` & upsert `social_accounts`.
  - Task 31: Adapter X (`internal/publisher/x`) — OAuth2 PKCE, chunked media upload, `POST /2/tweets`, + suite test `httptest.NewServer`.
  - Task 32: Adapter Instagram (`internal/publisher/instagram`) — container Single/Carousel/Reels, parameter `thumb_offset` / `cover_url`, polling status `FINISHED`, `media_publish`, + suite test `httptest.NewServer`.
  - Task 33: Adapter TikTok (`internal/publisher/tiktok`) — `creator_info`, `inbox_draft` vs `direct_post` init, chunked video upload, polling status, + suite test `httptest.NewServer`.
  - Task 34: Job pemeliharaan token setiap 6 jam (cek `token_expires_at <= 7 hari`, auto-refresh, transisi `expiring_soon`/`reconnect_required`, notifikasi deduplikasi 24 jam).
  - Task 35: Frontend Settings → tab Akun Sosmed (tombol Connect OAuth, Refresh, status kesehatan `Active`/`Expiring Soon`/`Reconnect Required`, dan Soft-Disconnect dengan proteksi `409`).
* **Gerbang Verifikasi Slice 4:**
  ```powershell
  go test -race ./... -v
  pnpm --dir web run build
  ```

---

## Slice 5 — Hardening, Export JSON, Docker Packaging & E2E Smoke

* **File Plan Target:** `docs/superpowers/plans/slice-5-hardening-export-docker.md`
* **Migrasi DB:** Tidak ada migrasi baru.
* **Scope File Map:** `internal/httpapi/export_handler.go`, `internal/httpapi/middleware.go` (hardening audit), `Dockerfile`, `docker-compose.yml` (2 services penuh: `draftkuy` + `postgres:18-alpine`), `scripts/smoke-e2e.ps1`, `README.md`.
* **Tasks (36–40):**
  - Task 36: `GET /api/v1/workspace/export` (backup JSON lengkap tanpa membocorkan token terenkripsi) + tombol Export JSON di Settings.
  - Task 37: Audit & hardening keamanan (CSP + header keamanan, audit CSRF seluruh mutasi, batas memori rate limiter, cookie flags HTTPS, error 404/405 JSON).
  - Task 38: `Dockerfile` multi-stage (`node:26-alpine` → `golang:1.27.5-alpine` → `alpine` non-root user) & `docker-compose.yml` 2 container lengkap (`draftkuy` + `postgres:18-alpine`, volume `pgdata` + `media_data`, healthcheck).
  - Task 39: Skrip E2E Smoke Test Docker Compose (`PUBLISHER_MODE=mock`) menguji alur penuh `/setup` → mock accounts → upload media → compose + override → schedule & `Publish Now` → simulasi `partial_failed` → `Retry Failed Targets` → `Export JSON`.
  - Task 40: `README.md` panduan self-hosted, variabel `.env`, setup Cloudflare R2/S3, reverse proxy HTTPS, dan setup Developer App X / Meta / TikTok.
* **Gerbang Verifikasi Slice 5:**
  ```powershell
  docker compose up -d --build
  .\scripts\smoke-e2e.ps1
  ```

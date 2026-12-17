# DraftKuy — Master Task List (`TODO.md`)

> **MANDATORY AGENT INSTRUCTIONS (DO NOT SKIP):**
> 1. **Read First:** Selalu baca `TODO.md` di awal sesi/turn sebelum mengeksekusi tugas apa pun.
> 2. **Live Status Overwrite:** Sebelum mengerjakan task, ubah checkbox ke `[-]` (*in progress*). Segera setelah task selesai **dan** perintah verifikasi lulus (output dibaca & exit code 0), **wajib update dan overwrite** `TODO.md` dengan `[x]`, tanggal, serta hash commit pendek.
> 3. **No Unverified Checkmarks:** Dilarang mencentang `[x]` tanpa bukti uji/build terbaru (`verification-before-completion`).
> 4. **Sync Changelog:** Setiap batch/slice/patch selesai, wajib catat perubahan pada `CHANGELOG.md` menggunakan format SemVer `X.X.X`.

**Legend:** `[ ]` Pending · `[-]` In Progress · `[x]` Done (Verified)

---

## Pre-Implementation — Spec, Grill & Planning
- [x] **Pre-1:** PRD `docs/PRD.md` (`Q1`–`Q21` disetujui) — `2026-12-17`
- [x] **Pre-2:** UI/UX Mockup interaktif `docs/mockups/preview.html` (`DESIGN.md` Dark + Light *Warm Gallery*, ID/EN) — `2026-12-17`
- [x] **Pre-3:** Full Technical Spec `docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md` (`T1`–`T7` terkunci) — `2026-12-17`
- [x] **Pre-4:** Master 5-Slice Roadmap & Slice 1 TDD Plan di `docs/superpowers/plans/` — `2026-12-17`

---

## Slice 1 — Foundation, Auth, RBAC & `DESIGN.md` App Shell (`0.1.0`)
- [x] **Task 1:** Project Bootstrap, Git Init, Docker Compose (PostgreSQL 18) & Fail-Fast Config — `2026-12-17` (`ae14d38`)
- [x] **Task 2:** PostgreSQL 18 Pool & Embedded `goose` SQL Migrations (`00001_slice1_auth_workspace.sql`) — `2026-12-17` (`f5c4a72`)
- [x] **Task 3:** Crypto Primitives (`argon2id`, `AES-256-GCM`, Random Opaque Tokens) — `2026-12-17` (`130f80b`)
- [x] **Task 4:** Auth, Initial Setup (`/setup`), 48h Single-Use Invites & Team RBAC Service — `2026-12-17` (`84e4d58`)
- [x] **Task 5:** Security Middleware (Auth Cookie, `RequireOwner`, CSRF Origin, Login Rate Limiter) — `2026-12-17` (`2073a1c`)
- [x] **Task 6:** HTTP API Handlers (`/healthz`, Setup, Auth, Preferences, Workspace, Team) & Server Entrypoint *(Checkpoint 1)* — `2026-12-17` (`49235b4`)
- [x] **Task 7:** Frontend Scaffold (`web/`), `DESIGN.md` Tokens Dark/Light & i18n (`id` Default + `en`) — `2026-12-17` (`4a3cd12`)
- [x] **Task 8:** Frontend Auth Pages (`/setup`, `/login`, `/invite/:token`) & Session Router — `2026-12-17` (`a41aa28`)
- [x] **Task 9:** App Shell (`DESIGN.md` 248px Collapsible Sidebar + Topbar) & Working Settings Page — `2026-12-17` (`b0f25d3`)
- [x] **Task 10:** End-to-End Slice 1 Verification & Single-Binary Smoke Test — `2026-12-17` (`v0.1.0`)

---

## Slice 2 — Media Library, Post CRUD, Board & Split-View Composer (`0.2.0`)
- [x] **Task 11:** Migrasi `00002_slice2_accounts_media_posts.sql` (`social_accounts`, `media_assets`, `posts`, `post_media`, `post_targets`) — `2026-12-17` (`ceead63`)
- [x] **Task 12:** `internal/storage` (`StorageProvider`: `local` atomic + HMAC-signed 2h URL + HTTP `Range`, dan `s3`) — `2026-12-17` (`8f57b1d`)
- [x] **Task 13:** `internal/media` (Streaming Multipart, Magic-Bytes MIME, 20MB/500MB limit, 3-point `409 MEDIA_IN_USE` lock) — `2026-12-17` (`e2b230b`)
- [x] **Task 14:** Social Accounts API (`GET /accounts`, `DELETE /accounts/{id}` soft-disconnect + `409`, `POST /accounts/mock`) — `2026-12-17` (`bc24a03`)
- [x] **Task 15:** `internal/validator` (Pure-Go `ValidateDraft` untuk X, Instagram, dan TikTok + unit tests) — `2026-12-17` (`50b5f57`)
- [x] **Task 16:** `internal/posts` (CRUD `Base Draft` + overrides, `expected_updated_at` `409`, Duplicate 1-klik, Board & Calendar queries) — `2026-12-17` (`7e6dcf7`)
- [x] **Task 17:** HTTP Handlers `/media`, `/media/files/*`, `/accounts`, `/posts` + Postgres 18 Integration Tests — `2026-12-17` (`e60fb6f`)
- [x] **Task 18:** Frontend Media Library (`/media`) dengan XHR Progress/Abort & Video Metadata Probe — `2026-12-17` (`37df692`)
- [x] **Task 19:** Frontend Draft Board (`/board` Kanban 5 Kolom + List Toggle + `@dnd-kit` Optimistic + Mock Accounts) — `2026-12-17` (`7980e73`)
- [x] **Task 20:** Frontend Split-View Composer (`/composer`, Override Tabs + Reset, Video Cover Scrubber + IG Cover, Live Preview) — `2026-12-17` (`343265c · v0.2.0`)

---

## Slice 3 — Content Calendar, Scheduler Worker, Mock Publisher & Alerts (`0.3.0`)
- [x] **Task 21:** Migrasi `00003_slice3_scheduler_alerts.sql` (webhook `workspaces`, `publish_logs`, `notifications`) — `2026-12-17` (`95948b4`)
- [x] **Task 22:** Kontrak `PublisherAdapter` & `internal/publisher/mock` (`[MOCK_TRANSIENT]`, `[MOCK_PERMANENT]`, `[MOCK_DELAY_3S]`) — `2026-12-17` (`241f88f`)
- [x] **Task 23:** `internal/posts` Aksi Jadwal (`Schedule`, `Unschedule`, `PublishNow`, `Retry` idempotensi + rollup status) — `2026-12-17` (`9ff911b`)
- [x] **Task 24:** `internal/notifier` (In-App Alerts, Async Telegram Bot & Discord Webhook + `test-webhook`) — `2026-12-17` (`eec4ed2`)
- [x] **Task 25:** `internal/scheduler` (Ticker 30s + `wakeCh`, `SKIP LOCKED`, semaphore 3, stale lock 10m, backoff 3×, grace 2h) — `2026-12-17` (`eca3aeb`)
- [x] **Task 26:** Concurrency & Idempotency Postgres 18 Integration Tests (0 double-post & `partial_failed`) — `2026-12-17` (`eca3aeb`)
- [x] **Task 27:** Frontend Content Calendar (`/calendar` Bulan/Minggu + Drag-Drop + Slide-Over Detail Drawer) — `2026-12-17` (`c532b79`)
- [x] **Task 28:** Frontend Notification Center & Settings Tab Webhook Telegram/Discord — `2026-12-17` (`c532b79`)

---

## Slice 4 — Live OAuth2 & X / Instagram / TikTok Adapters (`0.4.0`)
- [x] **Task 29:** **[MANDATORY GATE]** Verifikasi Dokumentasi Resmi Live API Desember 2026 (X v2 Media, Meta IG Login/Graph, TikTok v2) — `2026-12-17` (`docs/superpowers/plans/2026-12-17-slice-4-oauth-live-adapters.md`)
- [x] **Task 30:** Generic OAuth2 PKCE + Signed `HttpOnly` Cookie State (`/oauth/{platform}/start`, `/callback`, `/refresh`) — `2026-12-17` (`e0713de`, `8454623`)
- [x] **Task 31:** Adapter Live X (`internal/publisher/x`) + suite `httptest.NewServer` — `2026-12-17` (`fab0eab`)
- [x] **Task 32:** Adapter Live Instagram (`internal/publisher/instagram`) + suite `httptest.NewServer` — `2026-12-17` (`da014d2`)
- [x] **Task 33:** Adapter Live TikTok (`internal/publisher/tiktok`) + suite `httptest.NewServer` — `2026-12-17` (`31cb6b1`)
- [x] **Task 34:** Job Pemeliharaan Token 6 Jam (H-7 `expiring_soon` / `reconnect_required` + 24h deduplicated alerts) — `2026-12-17` (`8454623`)
- [x] **Task 35:** Frontend Settings Tab Akun Sosmed (Live OAuth Connect, Refresh, Status Kesehatan, Soft-Disconnect) — `2026-12-17` (`4cd231c`)

---

## Slice 5 — Hardening, Export JSON, Docker Packaging & E2E Smoke (`0.5.0`)
- [x] **Task 36:** `GET /api/v1/workspace/export` (Backup JSON Portabel) + Tombol Export di Settings — `2026-12-17` (`1d45a07`)
- [x] **Task 37:** Security Hardening Audit (CSP, Security Headers, CSRF, Rate Limiter, JSON Error 404/405) — `2026-12-17` (`1d45a07`)
- [x] **Task 38:** Multi-Stage Non-Root `Dockerfile` & `docker-compose.yml` 2 Container (`draftkuy` + `postgres:18-alpine`) — `2026-12-17` (`6cc54be`, `23644ee`)
- [x] **Task 39:** Automated E2E Docker Compose Smoke Script (`PUBLISHER_MODE=mock`) — `2026-12-17` (`23644ee`)
- [x] **Task 40:** `README.md` Panduan Self-Hosted, Storage R2/S3, Reverse Proxy HTTPS, dan Setup OAuth X/Meta/TikTok — `2026-12-17` (Slice 5)

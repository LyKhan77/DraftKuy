# DraftKuy Slice 2: Media Library, Post CRUD, Board & Split-View Composer Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun *vertical slice* kedua DraftKuy: `StorageProvider` (`local` atomic + HMAC signed Range URL & `s3`), upload streaming media + proteksi hapus 3 titik (`409 MEDIA_IN_USE`), akun sosmed mock/soft-disconnect, validator platform X/IG/TikTok, Post CRUD (`Base Draft` + override target + `expected_updated_at` conflict lock + Duplicate), serta halaman `/media`, `/board` (Kanban & List + `@dnd-kit`), dan `/composer` (Split-View + Video Cover Scrubber + Live Preview).

**Architecture:** Mengikuti [2026-12-17-draftkuy-full-spec.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md) Bagian 2.2, 3, 4, 5, dan 8. Paket Go baru terisolasi sesuai tanggung jawab (`storage`, `media`, `accounts`, `validator`, `posts`) lalu disambungkan ke `httpapi` dan frontend React SPA.

**Tech Stack:** Go `1.27.5`, PostgreSQL `18`, `aws-sdk-go-v2`, `golang.org/x/image`, React `19.3`, Vite `8.4`, Tailwind `4.3`, `motion/react`, `@tanstack/react-query`, `@dnd-kit`.

---

## File Structure Map (Slice 2)

| File | Responsibility |
| :--- | :--- |
| `internal/config/config.go` | Tambah konfigurasi & validasi fail-fast driver `s3` |
| `internal/db/migrations/00002_slice2_accounts_media_posts.sql` | Skema `social_accounts`, `media_assets`, `posts`, `post_media`, `post_targets` |
| `internal/storage/provider.go`, `local.go`, `s3.go` | `StorageProvider` (`PutStream`, `Open`, `Delete`, `PublicOrSignedURL`) |
| `internal/media/sniff.go`, `service.go` | Magic-bytes MIME sniffer, decoding dimensi, upload streaming, proteksi 3 titik `409` |
| `internal/accounts/service.go` | `ListActive`, `GetByID`, `CreateMock` (`PUBLISHER_MODE=mock`), `SoftDisconnect` |
| `internal/validator/validator.go` | Validasi murni Go X (280 + `t.co`), IG (Single/Carousel/Reels + HTTPS), TikTok (Video + opsi) |
| `internal/posts/types.go`, `service.go` | CRUD `Base Draft` + override, `expected_updated_at` lock, Duplicate, Board/Calendar query |
| `internal/httpapi/media_handlers.go`, `account_handlers.go`, `post_handlers.go`, `server.go` | Endpoint `/media`, `/media/files/*`, `/accounts`, `/posts` + wiring `cmd/server/main.go` |
| `web/src/lib/api.ts`, `web/src/hooks/useSlice2.ts` | Helper XHR upload progress/abort, `<video>` probe, hook Query/Mutation |
| `web/src/pages/MediaPage.tsx`, `BoardPage.tsx`, `ComposerPage.tsx`, `SettingsPage.tsx` | Halaman Media Library, Draft Board Kanban/List, Split-View Composer + Video Cover Scrubber, & Mock Accounts |

---

## Ordered Tasks (11–20)

- [ ] **Task 11:** Migrasi `00002_slice2_accounts_media_posts.sql` & validasi config S3 di `internal/config`.
- [ ] **Task 12:** `internal/storage` (`local.go` atomic + HMAC signed 2h URL + HTTP `Range`; `s3.go` streaming multipart + public/presigned URL).
- [ ] **Task 13:** `internal/media` (streaming multipart reader, magic-bytes JPG/PNG/WebP/MP4/MOV, batas 20MB/500MB, proteksi hapus 3 titik `409 MEDIA_IN_USE`).
- [ ] **Task 14:** `internal/accounts` (`ListActive`, `CreateMock` mode mock, `SoftDisconnect` dengan `409 ACCOUNT_HAS_ACTIVE_SCHEDULES`).
- [ ] **Task 15:** `internal/validator` (validasi murni X, Instagram, TikTok sesuai Spec Bagian 4.2–4.3).
- [ ] **Task 16:** `internal/posts` (CRUD `Base Draft` + override target, `expected_updated_at` → `409 POST_CONFLICT`, Duplicate, query Board cursor & Calendar 62 hari, guard `publishing`/`posted`).
- [ ] **Task 17:** HTTP Handlers & wiring (`/api/v1/media`, `/media/files/*`, `/api/v1/accounts`, `/api/v1/posts`) + integration test Postgres 18.
- [ ] **Task 18:** Frontend Media Library (`/media`) dengan `XHR` progress/abort, `<video>` probe, & modal `409 MEDIA_IN_USE`.
- [ ] **Task 19:** Frontend Draft Board (`/board` Kanban 5 kolom & List toggle, `@dnd-kit` optimistic + rollback, fallback `<820px`) & tab Akun Mock di `/settings`.
- [ ] **Task 20:** Frontend Split-View Composer (`/composer`, `/composer/:id`: `Base Draft`, tab override + Reset, form adaptif, Video Cover Scrubber + IG Custom Cover, Live Preview, modal Batal/Hapus) + verifikasi build & smoke test `v0.2.0`.

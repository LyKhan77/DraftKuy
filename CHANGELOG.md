# Changelog

Format mengikuti [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) dan [Semantic Versioning](https://semver.org/spec/v2.0.0.html) (`X.X.X`).

> **MANDATORY AGENT VERSIONING RULES:**
> - Format versi: `MAJOR.MINOR.PATCH` (`X.X.X`).
> - `PATCH` (`0.0.X` / `0.X.Z`): perbaikan bug, penyesuaian konfigurasi/dokumen, atau *checkpoint* batch parsial yang terverifikasi.
> - `MINOR` (`0.X.0`): penyelesaian penuh 1 *vertical slice* yang lulus seluruh gerbang uji.
> - `MAJOR` (`1.0.0`): rilis produksi MVP self-hosted penuh.
> - Kelompokkan setiap entri di bawah `Added`, `Changed`, `Fixed`, atau `Security`.

## [Unreleased]

## [1.0.2] - 2026-12-18

### Added
- Panduan onboarding kontributor & agen di `AGENTS.md` serta pengecualian `TODO.md` dan berkas rencana (`docs/plans/`, `docs/superpowers/plans/`) di `.gitignore`.
- Dukungan `FILE_UPLOAD` chunked `PUT` langsung dari local storage pada adapter live TikTok (`internal/publisher/tiktok/adapter.go`, `cmd/server/main.go`) sehingga publish video TikTok lokal berjalan tanpa S3/R2 maupun verifikasi domain DNS, lengkap dengan unit test `TestTikTokAdapterFileUploadLocalStore`.

### Fixed
- Memperbaiki deteksi *magic bytes* MP4 ISO BMFF (`internal/media/sniff.go`, `internal/media/service.go`) agar file `.mp4` dengan box awal `free`/`skip`/`wide`/`uuid`/`moov`/`mdat` (termasuk ukuran 64-bit) diterima, disertai logging hint format yang ditolak (`SniffSignatureHint`).
- Memperbaiki bug upload media di halaman Buat Draft Baru (`web/src/pages/ComposerPage.tsx`) dan custom cover (`web/src/components/VideoCoverScrubber.tsx`) dengan men-snapshot `File` sebelum `e.target.value = ""` mengosongkan live `FileList` saat `await probeVideoMetadata(...)`, serta menambah guard `file instanceof Blob` di `web/src/lib/api.ts`.
- Menyesuaikan adapter live TikTok dengan spesifikasi Web Login Kit v2 (menghapus parameter PKCE Base64URL pada Web OAuth dan membatasi `/v2/user/info/` ke field `user.info.basic`: `open_id,avatar_url,display_name`, plus validasi field `error` pada respons token).

## [1.0.1] - 2026-12-18

### Fixed
- **Audit UI/UX (`impeccable`) & Perbaikan Interaksi:**
  - Menaikkan `z-index` header `AppShell` (`z-30`) dan memperbaiki positioning responsif `NotificationBell` (`fixed` dengan margin simetris di mobile `<640px`, `right-0` terangkat dengan `AnimatePresence` + `cubic-bezier(0.22, 1, 0.36, 1)`) agar popover notifikasi tidak pernah tertumpuk konten halaman atau keluar viewport.
  - Menyusun ulang tata letak collapsible sidebar saat kondisi terlipat (`76px`) sehingga ikon brand, tombol collapse/expand, navigasi, avatar pengguna, dan tombol logout tersusun vertikal tanpa saling bertumpuk, dilengkapi mobile backdrop scrim.
  - Memperbaiki *drag-and-drop* kartu Kanban di `/board` dengan `<DragOverlay>`, `pointerWithin` + `closestCorners` collision detection, `draggable={false}` pada thumbnail gambar/video agar native image-drag tidak membajak pointer, serta mendukung tarik kartu `scheduled` kembali ke `idea`/`drafting`/`ready` lewat `unschedulePost`.
  - Mengganti lebar paksa `min-w-[1120px]` pada `/board` dengan grid responsif berbasis CSS `@container` (`1 → 2 → 3 → 5` kolom) agar split kolom Kanban muat penuh tanpa scrollbar horizontal saat sidebar terbuka maupun terlipat.
  - Memperhalus transisi lebar sidebar, `layoutId` pil aktif, animasi popover/modal (`AnimatePresence`), ring `:focus-visible`, dan scrollbar tipis bertema Dark/Light di `index.css`.

## [1.0.0] - 2026-12-17

### Added
- **Rilis Penuh MVP Self-Hosted DraftKuy (Slices 1–5 Lengkap):**
  Seluruh alur fondasi otentikasi/RBAC, media & Composer split-view, Board Kanban/List, Content Calendar, worker scheduler PostgreSQL `SKIP LOCKED`, notifikasi in-app + Telegram/Discord, live OAuth2 PKCE + adapter X/Instagram/TikTok, ekspor JSON portabel, hardening keamanan, dan kemasan Docker Compose 2-container terverifikasi end-to-end.

## [0.5.0] - 2026-12-17

### Added
- **Slice 5 Selesai (Hardening, Export JSON, Docker Packaging & E2E Smoke):**
- Endpoint Owner-only `GET /api/v1/workspace/export` (`schema_version: 1`) + tombol **Ekspor Backup JSON** di `/settings` dengan verifikasi nol kebocoran secret (`password_hash`, `argon2id`, token OAuth, webhook).
- Hardening keamanan API (`Content-Security-Policy`, `Permissions-Policy`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `CSRFOriginCheck`, serta `APIJSONErrorWrapper` untuk respons JSON standar pada 404/405 `/api/*`).
- Packaging container produksi multi-stage non-root (`Dockerfile`, `.dockerignore`, `docker-compose.yml` 2 container `postgres:18-alpine` + `draftkuy`, `.env.example`).
- Skrip E2E lintas platform `scripts/smoke-e2e.mjs` terverifikasi langsung terhadap stack Docker Compose (`setup` → `accounts/mock` → `media/upload` → `posts` → `publish-now` → polling `posted` → `workspace/export` → `404` JSON).
- Dokumentasi lengkap self-hosted di `README.md`.

## [0.4.0] - 2026-12-17

### Added
- **Slice 4 Selesai (Live OAuth2 PKCE & Adapter Resmi X, Instagram, TikTok):**
- Endpoint OAuth2 PKCE + cookie state terenkripsi `draftkuy_oauth_state`: `GET /api/v1/oauth/{platform}/start`, `GET /api/v1/oauth/{platform}/callback`, dan `POST /api/v1/accounts/{id}/refresh`, serta `oauth_providers` pada `/api/v1/me`.
- Job pemeliharaan token periodik 6 jam (`internal/scheduler/token_health.go`) untuk auto-refresh menjelang kedaluwarsa (H-24j), transisi H-7 `expiring_soon` / `reconnect_required`, serta notifikasi terdeduplikasi 24 jam (`NotifyDeduplicated`).
- Wiring mode `PUBLISHER_MODE=live|mock` pada `cmd/server/main.go`.
- Antarmuka **Hubungkan Akun Live** (`X`, `Instagram`, `TikTok`), tampilan masa berlaku token, detail error koneksi, callback query feedback, dan tombol **Segarkan Token** di `/settings`.
- Paritas i18n ID/EN (`217/217` key), `tsc --noEmit` + Vite build sukses, embed binary bersih, dan `36/36` test Go lulus di 19 paket.

## [0.3.1] - 2026-12-17

### Added
- Verifikasi kontrak resmi API Desember 2026 (`docs/superpowers/plans/2026-12-17-slice-4-oauth-live-adapters.md`).
- Paket `internal/oauth` (`GeneratePKCE` S256, `SealState` / `OpenState` AES-256-GCM cookie state), konfigurasi opsional OAuth (`X_CLIENT_*`, `INSTAGRAM_APP_*`, `TIKTOK_CLIENT_*`), dan persistensi token terenkripsi (`UpsertOAuthAccount`, `GetWithTokens`, `UpdateTokens`, `SetHealth`) di `internal/accounts`.
- Adapter live `internal/publisher/x` (X OAuth2 PKCE + Media Upload v2 `initialize`/`append`/`finalize`/status + `POST /2/tweets`), `internal/publisher/instagram` (IG Login Graph `v27.0` long-lived token exchange/refresh + Single/Reels/Carousel), dan `internal/publisher/tiktok` (TikTok Content Posting API v2 `inbox_draft` + `direct_post` + `creator_info`), masing-masing terverifikasi `httptest.NewServer`.

## [0.3.0] - 2026-12-17

### Added
- **Slice 3 Selesai (Content Calendar, Worker Scheduler, Mock Publisher & Alerting):**
- Halaman `/calendar` dengan tampilan **Bulan & Minggu**, *drag-and-drop* penjadwalan ulang berbasis `@dnd-kit/core` sesuai zona waktu workspace, serta slide-over Detail Drawer (ringkasan target, link post terbit, riwayat `publish_logs`, Jadwal Ulang, Batal Jadwal, Terbitkan Sekarang, dan Coba Ulang Target Gagal).
- Bilah penjadwalan & publikasi langsung di `/composer` (auto-save sebelum *Schedule* / *Publish Now*, *Unschedule*, *Retry* target gagal/terlewat dengan mode `patch_targets_only`, banner isu validasi per platform, dan panel Status Target & Log Publikasi).
- Komponen `NotificationBell` pada topbar `AppShell` dengan badge jumlah belum dibaca, popover riwayat peringatan, navigasi ke post terkait, dan tombol *Tandai semua dibaca*.
- Bagian pengaturan **Notifikasi Webhook (Telegram & Discord)** khusus Owner di `/settings` dengan status konfigurasi terenkripsi, *Uji Kirim*, dan tombol hapus saluran.
- Paritas i18n penuh ID/EN (`204/204` key), `tsc --noEmit` + Vite build sukses, embed Go binary bersih, dan `29/29` test Go lulus di 15 paket.

## [0.2.1] - 2026-12-17

### Added
- Migrasi `00003_slice3_scheduler_alerts.sql` (`workspaces` kolom webhook terenkripsi Telegram Bot/Discord, tabel `publish_logs`, tabel `notifications`).
- Kontrak `internal/publisher.PublisherAdapter` & `internal/publisher/mock` dengan simulasi deterministik (`[MOCK_TRANSIENT]`, `[MOCK_PERMANENT]`, `[MOCK_DELAY_3S]`).
- Aksi jadwal & rollup di `internal/posts/schedule.go` (`Schedule`, `Unschedule`, `PublishNow`, `RetryFailed`, serta `RollupPostStatusTx` dengan row lock `FOR UPDATE` pada induk post).
- Paket `internal/notifier` untuk alert in-app cursor-paginated, `NotifyDeduplicated`, pengiriman async Telegram Bot & Discord Webhook (retry 5xx/429), serta `TestWebhook`.
- Worker `internal/scheduler` (`FOR UPDATE OF pt SKIP LOCKED`, semaphore batas 3 target paralel, timeout 5 menit, backoff `+1m/+5m/+15m`, jendela toleransi 2 jam → `missed`, dan pemulihan stale lock > 10 menit tanpa auto-republish).
- Endpoint HTTP Slice 3 (`POST /api/v1/posts/{id}/{schedule,unschedule,publish-now,retry}`, `GET /api/v1/notifications`, `POST /api/v1/notifications/read-all`, `POST /api/v1/workspace/test-webhook`) terhubung di `cmd/server/main.go`.

## [0.2.0] - 2026-12-17

### Added
- Migrasi PostgreSQL 18 `00002_slice2_accounts_media_posts.sql` (`social_accounts`, `media_assets` dengan `purpose`, `posts`, `post_media`, `post_targets`) serta validasi config S3/R2 di `internal/config`.
- Paket `internal/storage` (`StorageProvider`: driver `local` dengan penulisan atomic + HMAC-signed URL 2 jam + byte `Range`, serta driver `s3` streaming multipart via `aws-sdk-go-v2`).
- Paket `internal/media` dengan streaming multipart reader tanpa buffering RAM, inspeksi *magic bytes* (`JPG`, `PNG`, `WebP`, `MP4`, `MOV`), pembatasan ukuran `20 MB / 500 MB`, dan proteksi hapus 3 titik `409 MEDIA_IN_USE`.
- Paket `internal/accounts` (`ListActive`, `CreateMock` khusus `PUBLISHER_MODE=mock`, `SoftDisconnect` dengan `409 ACCOUNT_HAS_ACTIVE_SCHEDULES`) dan `internal/validator` untuk aturan X (`t.co`), Instagram (`Single`/`Carousel`/`Reels` + HTTPS + cover), serta TikTok.
- Paket `internal/posts` (CRUD `Base Draft` + override target, *optimistic lock* `expected_updated_at` → `409 POST_CONFLICT`, 1-klik `Duplicate`, cursor pagination Board, range query Calendar 62 hari, dan guard status `publishing`/`posted`).
- Antarmuka `/media` (progress & abort upload via `XHR`, probe `<video>`, modal daftar jadwal pemblokir), `/board` (Kanban 5 kolom + List view + `@dnd-kit` optimistic rollback + panel Akun Simulasi di `/settings`), dan `/composer` Split-View lengkap dengan `VideoCoverScrubber`, Custom Cover Reels, dan `LivePreview`.

## [0.1.0] - 2026-12-17

### Added
- Scaffold frontend React `19.3.1`, TypeScript, Vite `8.4.4`, dan Tailwind CSS `4.3.5` di `web/` dengan paket `motion`, `lucide-react`, `@tanstack/react-query`, dan `react-router-dom`.
- Sistem token warna & tipografi `DESIGN.md` (`Dark Studio` `#101012` default + adaptasi `Light Warm Gallery` `#FAF9F6`, `Instrument Serif` + `Inter Tight` + `JetBrains Mono`, tombol CTA tunggal gradien `#FF4D8D → #FF7A33`).
- Lokalisasi multi-bahasa `ID` (default) & `EN` dengan paritas 46 key statis serta penerjemah `error.code` API.
- Alur halaman autentikasi (`/setup`, `/login`, `/invite/:token`) dan router terproteksi yang menghormati `prefers-reduced-motion` (`<MotionConfig reducedMotion="user">`).
- `AppShell` dengan sidebar `248px` (dapat diciutkan ke `72px` dan *drawer* mobile `<820px`), topbar toggle bahasa & tema instan ke backend, serta halaman `/settings` fungsional (ubah nama/timezone workspace & manajemen undangan tim 48 jam / status member untuk `Owner`).
- Verifikasi end-to-end single-binary `bin/draftkuy.exe` (`go:embed` SPA + `/healthz` + `/api/v1/setup/status` + `/setup` & aset JS `200 OK`).

## [0.0.2] - 2026-12-17

### Added
- Bootstrap modul Go `1.27.5`, konfigurasi fail-fast `internal/config` (`DATABASE_URL`, `ENCRYPTION_KEY` 32 byte), serta `docker-compose.yml` untuk PostgreSQL 18 (`postgres:18-alpine`).
- Pool `pgx/v5` dan migrasi SQL `goose` ter-embed `00001_slice1_auth_workspace.sql` (`workspaces`, `users`, `sessions`, `invitations`).
- Primitif kriptografi `internal/auth` (`argon2id`, `AES-256-GCM`, token opaq SHA-256) serta service `/setup`, login/logout, undangan tim 48 jam sekali pakai, preferensi user, pengaturan workspace, dan RBAC `Owner`/`Member`.
- Middleware keamanan `internal/httpapi` (HTTP-only session cookie, `RequireOwner`, proteksi CSRF `Origin`/`Referer`, rate-limiter login 10/15m, dan response JSON terstruktur dengan `issues`).
- Handler REST `/healthz` (`{ok: true, db: "ok"}`), auth/setup/team/workspace, `GET /api/v1/me` (menyertakan `publisher_mode` & `storage_driver`), serta pembungkus SPA `go:embed` dan entrypoint `cmd/server/main.go`.

### Fixed
- Penyesuaian volume PostgreSQL 18 di `docker-compose.yml` ke `/var/lib/postgresql` dan binding port host dev ke `127.0.0.1:${POSTGRES_PORT:-55432}:5432` agar tidak bentrok dengan service Postgres lokal di port `5432`.

## [0.0.1] - 2026-12-17

### Added
- Dokumen kebutuhan produk `docs/PRD.md` (`Q1`–`Q21`) untuk MVP DraftKuy (self-hosted first, SaaS-ready, X/Instagram/TikTok, tanpa AI di v0.1).
- Mockup UI/UX interaktif `docs/mockups/preview.html` yang mengikuti `DESIGN.md` (Dark Studio `#101012` default + Light *Warm Gallery* `#FAF9F6`, toggle `ID`/`EN`, Board, Split-View Composer + Video Cover Scrubber, Calendar, Media, Settings).
- Spesifikasi teknis penuh `docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md` (`T1`–`T7` terkunci).
- Peta jalan 5 *vertical slice* `docs/superpowers/plans/2026-12-17-master-slice-roadmap.md` dan rencana TDD kanonikal Slice 1 `docs/superpowers/plans/2026-12-17-slice-1-foundation-auth-shell.md`.
- Berkas pelacakan tugas `TODO.md` dan riwayat perubahan `CHANGELOG.md`.

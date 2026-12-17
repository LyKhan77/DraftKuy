# Changelog

Format mengikuti [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) dan [Semantic Versioning](https://semver.org/spec/v2.0.0.html) (`X.X.X`).

> **MANDATORY AGENT VERSIONING RULES:**
> - Format versi: `MAJOR.MINOR.PATCH` (`X.X.X`).
> - `PATCH` (`0.0.X` / `0.X.Z`): perbaikan bug, penyesuaian konfigurasi/dokumen, atau *checkpoint* batch parsial yang terverifikasi.
> - `MINOR` (`0.X.0`): penyelesaian penuh 1 *vertical slice* yang lulus seluruh gerbang uji.
> - `MAJOR` (`1.0.0`): rilis produksi MVP self-hosted penuh.
> - Kelompokkan setiap entri di bawah `Added`, `Changed`, `Fixed`, atau `Security`.

## [Unreleased]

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

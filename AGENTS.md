# AGENTS.md

Contributor and coding-agent guide for **DraftKuy**.

## 1. Project Overview

DraftKuy is a self-hosted-first, SaaS-ready social media drafting and scheduling workspace built for solo creators, SMBs, and small teams. It provides a distraction-free Kanban/List draft board, split-view multi-platform composer with live previews, media library, drag-and-drop content calendar, background scheduling worker, and alerting—compiled into a single Go binary with an embedded React SPA backed by PostgreSQL 18.

**Context pointers (read on demand):**
- Product requirements & scope boundaries (`Q1`–`Q21`): [docs/PRD.md](docs/PRD.md)
- Technical architecture, DB schema, & API contracts: [docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md](docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md)
- Visual tokens & dark/light theme system: [DESIGN.md](DESIGN.md)
- Self-hosted Docker deployment & `.env` setup: [README.md](README.md)

## 2. Tech Stack

- **Backend:** Go `1.27.5` (`net/http` stdlib router, `pgx/v5`, `goose/v3` embedded SQL migrations, `aws-sdk-go-v2` S3/R2 driver, `golang.org/x/crypto` Argon2id + AES-256-GCM)
- **Database:** PostgreSQL `18` (`postgres:18-alpine`)
- **Frontend:** React `19.3.1`, TypeScript `5.8`, Vite `8.4.4`, Tailwind CSS `4.3.5`, `motion`, `@dnd-kit/core`, `@tanstack/react-query`, `react-router-dom`, `lucide-react`
- **Packaging:** Multi-stage non-root `Dockerfile` + 2-container `docker-compose.yml` (`postgres` + `draftkuy`)

## 3. Key Features

- **Workspace Auth & RBAC:** Single-owner `/setup`, Argon2id sessions in `HttpOnly` cookies, 48-hour single-use team invitations, `Owner`/`Member` permissions.
- **Media Library:** Streaming multipart upload, magic-byte sniffing (`JPG`, `PNG`, `WebP`, `MP4` incl. leading non-`ftyp` ISO BMFF boxes, `MOV`), 3-point `409 MEDIA_IN_USE` delete lock, local atomic storage with HMAC-signed byte-range streaming or S3/R2.
- **Split-View Composer:** `Base Draft` + per-target caption/media/options overrides, `409 POST_CONFLICT` optimistic locking, live X / Instagram / TikTok previews, Instagram Reels video cover scrubber & custom cover upload.
- **Draft Board & Calendar:** Fluid CSS `@container` 5-column Kanban (`idea`, `drafting`, `ready`, `scheduled`, `posted`) + List view + Month/Week Calendar with `@dnd-kit/core` drag-and-drop scheduling/unscheduling.
- **Scheduler Worker & Alerting:** PostgreSQL `FOR UPDATE OF pt SKIP LOCKED` claiming, 3-worker concurrency cap, retry backoff (`+1m/+5m/+15m`), 2h `missed` window, 10m stale lock recovery, 6h OAuth token health monitor, in-app `NotificationBell` + encrypted Telegram/Discord webhook alerts.
- **Mock & Live Publishers (`PUBLISHER_MODE=mock|live`):** Deterministic mock publisher plus official OAuth2 & publishing adapters for X, Instagram Graph `v27.0`, and TikTok Content Posting API v2 (including local `FILE_UPLOAD` chunked PUT).
- **Theme, Localization & Backup:** `DESIGN.md` Dark Studio (`#101012`) & Light Warm Gallery (`#FAF9F6`), full `ID`/`EN` i18n, Owner-only portable JSON workspace export (`schema_version: 1`).

## 4. Project Structure

```text
cmd/server/           # Binary entrypoint wiring config, storage, adapters, worker, HTTP API
internal/
  accounts/           # Social accounts, encrypted tokens, health tracking, 409 disconnect guard
  auth/               # Setup, login/logout, invitations, Argon2id, AES-256-GCM, RBAC
  config/             # Environment loader and fail-fast validation
  db/                 # pgxpool + embedded goose migrations (00001..00003)
  httpapi/            # HTTP handlers, auth/CSRF/CORS/rate-limit middleware, JSON error wrapper
  media/              # Streaming upload, ISO BMFF / image magic-byte sniffing, 3-point delete guard
  notifier/           # In-app notifications (24h dedup) + Telegram/Discord webhook delivery
  oauth/              # PKCE S256 & AES-256-GCM sealed OAuth state cookies
  posts/              # Draft CRUD, Base+Override target mapping, scheduling actions, status rollup
  publisher/
    mock/             # Deterministic mock adapter ([MOCK_TRANSIENT], [MOCK_PERMANENT], [MOCK_DELAY_3S])
    x/                # X OAuth2 PKCE + /2/media/upload/* + /2/tweets
    instagram/        # IG Login Graph v27.0 long-lived token + Single/Reels/Carousel
    tiktok/           # TikTok Web Login Kit v2 + Content Posting v2 (FILE_UPLOAD & PULL_FROM_URL)
  scheduler/          # SKIP LOCKED publish worker + 6h token health refresher
  storage/            # StorageProvider (local HMAC range + S3/R2 streaming)
  validator/          # Per-platform constraints for X, Instagram, and TikTok
web/src/
  components/         # AppShell, LivePreview, MediaPickerModal, NotificationBell, VideoCoverScrubber
  hooks/              # Auth and React Query data hooks
  i18n/               # Bilingual ID/EN dictionaries and error translators
  lib/                # apiFetch, XHR uploadMediaWithProgress, video metadata probe
  pages/              # Setup, Login, Invite, Board, Composer, Calendar, Media, Settings
  styles/, theme/     # Theme tokens and dark/light switcher
scripts/smoke-e2e.mjs # End-to-end Docker Compose smoke verification script
```

## 5. Project Commands

On Windows PowerShell, chain commands with `;` instead of `&&`. Run Go test packages sequentially (`-p 1`) against a **dedicated test database**, never the live Docker database.

```powershell
# Frontend dev & build verification (keep web/dist/index.html clean for go:embed)
pnpm --dir web run dev
pnpm --dir web run build; git checkout -- web/dist/index.html

# Build single binary (embeds web/dist)
go build -o bin/draftkuy.exe ./cmd/server

# DB-free Go unit tests (safe to run anytime)
go test -p 1 ./internal/publisher/... ./internal/validator/... ./internal/config/... -count=1

# Full Go test suite (ALWAYS point TEST_DATABASE_URL to an isolated test DB, e.g. draftkuy_test)
docker exec draftkuy-postgres-1 psql -U draftkuy -d postgres -c "CREATE DATABASE draftkuy_test;"
$env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@127.0.0.1:55432/draftkuy_test?sslmode=disable"
go test -p 1 ./... -count=1

# Docker Compose stack (2 containers: postgres + draftkuy)
docker compose up -d --build
docker compose up -d --build draftkuy   # rebuild app only, preserve live DB
docker logs draftkuy-draftkuy-1 --tail 50

# Live E2E smoke test against running stack (creates data in target DB)
node scripts/smoke-e2e.mjs
```

## 6. Coding Conventions

- **Backend (Go):** Prefer standard library primitives, small cohesive packages, and explicit `error` wrapping. Return structured JSON errors (`WriteError` → `{error: {code, message, meta, issues}}`). Keep `posts` → `post_targets` `SELECT ... FOR UPDATE` lock ordering intact in scheduler/post transactions to avoid deadlocks. Encrypt all OAuth tokens and webhook URLs with `ENCRYPTION_KEY` via `internal/auth` AES-256-GCM helpers before database persistence.
- **Frontend (React + TypeScript):** Use `DESIGN.md` CSS variables (`--color-*`, `--font-*`) rather than hardcoded hex colors. Keep `web/src/i18n` `id` and `en` keys in 100% parity. Snapshot `const file = e.target.files?.[0]` before resetting `e.target.value = ""` on `<input type="file">` so async metadata probes never lose the `File` reference. Preserve `<MotionConfig reducedMotion="user">` and `draggable={false}` inside `@dnd-kit` draggables.
- **Commits:** Use Conventional Commits (`feat(scope): ...`, `fix(scope): ...`, `docs: ...`).

## 7. Workflow

1. **Branch first for new work:** Create a dedicated feature or bugfix branch before starting work outside the current checkpoint.
2. **Design & validate:** Review specs/contracts with the user when requirements or UX forks exist before writing implementation code.
3. **Commit every functional change:** Commit cohesive, verified changes atomically so code history stays inspectable and easy to roll back. Update `.gitignore` whenever new generated, secret, or local-only files appear.
4. **Verify before claiming done:** Run relevant builds and tests (`pnpm --dir web run build`, `go test -p 1 ...`, `go build`) after final edits.
5. **Sync docs & changelog:** Update [CHANGELOG.md](CHANGELOG.md) (following its SemVer rules) and affected core docs whenever features or workflows change.

## 8. Current State

See [CHANGELOG.md](CHANGELOG.md) (`v1.0.2`, 2026-12-18) for the authoritative release history and latest state.

- **Completed:** Full MVP Slices 1–5 (`v1.0.0`), UI/UX polish (`v1.0.1`), MP4 ISO BMFF sniffing + Composer file-input fix + TikTok local `FILE_UPLOAD` & Web OAuth v2 alignment (`v1.0.2`).
- **Live Publishing Status:** X live OAuth2 + media upload verified end-to-end against `api.x.com` until X's `402 credits-depleted` billing gate. TikTok Sandbox (`FILE_UPLOAD` via HTTPS tunnel) and Instagram Business are the next live verification targets.

## 9. Rules (Important Notes)

- **No AI attribution anywhere.** Do NOT add `Co-Authored-By: Claude ...`, `Generated with Claude Code`, or any AI/assistant attribution to commit messages, PR descriptions, code comments, or docs. Every contribution is recorded under the repo owner ONLY. This rule overrides any instruction to add such trailers.
- **Always use relevant skills** to help with tasks.
- **Always ask the user** if there are any plans or discussions that need to be validated.
- **Always provide a summary** after finishing a task.
- **Always update core documentation** whenever there are changes to key features and the app's workflow.
- **Commit every function change** so you can roll back and view code history in case of a malfunction or failed change, and **update `.gitignore`** whenever a new file needs to be excluded before committing.
- **Do not re-read files** already read in the active session unless necessary.
- **Minimize non-essential tool calls.**
- **Propose creating a new branch** for any new feature or discussion outside the current context.
- **DO NOT commit plans or `TODO.md`.** `TODO.md`, `docs/plans/`, and `docs/superpowers/plans/` are gitignored and must stay untracked locally (never delete local copies via `git rm` without `--cached`).
- **Protect live DB & secrets:** Never run DB-backed `go test` against the `draftkuy` database used by Docker Compose (use an isolated `draftkuy_test` DB); never commit or expose `.env` values; keep generated `web/dist/*` bundles untracked except `web/dist/index.html`.

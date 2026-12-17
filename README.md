# DraftKuy

Self-hosted-first, SaaS-ready social media drafting & scheduling workspace for solo creators and small teams (**X**, **Instagram**, and **TikTok**).

Built as a single embedded Go binary (`cmd/server`) with PostgreSQL 18, React 19 SPA (`web/`), zero-Redis/zero-FFmpeg runtime dependencies, dark-first studio UI (`#101012` + Warm Gallery Light `#FAF9F6`), and bilingual ID/EN localization.

---

## Quick Start (Docker Compose)

1. Copy environment template and generate a 32-byte encryption key:
   ```bash
   cp .env.example .env
   openssl rand -hex 32   # put into ENCRYPTION_KEY=
   ```
2. Start PostgreSQL 18 and DraftKuy:
   ```bash
   docker compose up -d --build
   ```
3. Open `http://localhost:8080` to complete initial Owner & Workspace setup (`/setup`).

---

## Configuration Reference (`.env`)

| Variable | Required | Default | Description |
|---|---|---|---|
| `APP_URL` | Yes | `http://localhost:8080` | Canonical external URL (`https://...` sets `Secure` cookies & OAuth redirect URI) |
| `PORT` | No | `8080` | HTTP listen port |
| `DATABASE_URL` | Yes | — | PostgreSQL 18 connection string |
| `ENCRYPTION_KEY` | Yes | — | **64 hex chars (32 bytes)** AES-256-GCM key for OAuth tokens & webhooks |
| `PUBLISHER_MODE` | No | `mock` | `mock` (deterministic simulation) or `live` (real X/Instagram/TikTok APIs) |
| `STORAGE_DRIVER` | No | `local` | `local` (`/data`) or `s3` (S3 / Cloudflare R2) |
| `DATA_DIR` | No | `./data` | Local media directory when `STORAGE_DRIVER=local` |
| `S3_ENDPOINT`, `S3_BUCKET`, `S3_REGION`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_PUBLIC_BASE_URL` | If `s3` | — | S3/R2 bucket credentials + public HTTPS base URL for live Instagram/TikTok media pulls |
| `X_CLIENT_ID`, `X_CLIENT_SECRET` | Optional | — | X API v2 OAuth2 PKCE credentials |
| `INSTAGRAM_APP_ID`, `INSTAGRAM_APP_SECRET` | Optional | — | Meta Instagram Login App credentials |
| `TIKTOK_CLIENT_KEY`, `TIKTOK_CLIENT_SECRET` | Optional | — | TikTok Content Posting API v2 credentials |

---

## Object Storage (Cloudflare R2 / S3) & Live Media

Live publishing to **Instagram Graph API** and **TikTok `PULL_FROM_URL`** requires publicly reachable HTTPS media URLs (`S3_PUBLIC_BASE_URL`). Configure `STORAGE_DRIVER=s3` with your R2/S3 credentials so uploaded assets stream directly without full RAM buffering. X v2 (`media.write`) reads bytes via chunked upload directly from the configured storage provider.

---

## HTTPS Reverse Proxy (Caddy / Nginx)

Run DraftKuy behind a TLS reverse proxy in production with `APP_URL=https://draftkuy.example.com`:

```caddyfile
draftkuy.example.com {
    reverse_proxy 127.0.0.1:8080
    request_body {
        max_size 520MB
    }
}
```

Ensure `client_max_body_size 520m;` (Nginx) or equivalent is enabled for 500 MB video uploads.

---

## Live OAuth2 Redirect URIs

Set `PUBLISHER_MODE=live`, configure each platform's client credentials in `.env`, and whitelist these exact callback URLs in your developer portals:

- **X (`x.com`, scopes `tweet.read tweet.write users.read media.write offline.access`):**
  `{APP_URL}/api/v1/oauth/x/callback`
- **Instagram (`graph.instagram.com`, scopes `instagram_business_basic,instagram_business_content_publish`):**
  `{APP_URL}/api/v1/oauth/instagram/callback`
- **TikTok (`open.tiktokapis.com`, scopes `user.info.basic,video.upload,video.publish`):**
  `{APP_URL}/api/v1/oauth/tiktok/callback`

---

## Backup & Portable Export

- **Portable Workspace JSON (UI/API):** Workspace Owners can download `GET /api/v1/workspace/export` (or click **Export JSON Backup** in **Settings**) containing workspace settings, member roster (no password hashes), account metadata (no tokens), media metadata, posts, schedules, and publish audit logs.
- **Database Snapshot:** Back up the `pgdata` volume with `pg_dump`.
- **Local Media:** Back up the `draftkuy_data` volume (`/data`) when `STORAGE_DRIVER=local`.

---

## Development & Verification

```bash
# Start local Postgres 18 (host port 55432 by default)
docker compose up -d postgres

# Backend test suite (run sequentially against shared TEST_DATABASE_URL)
TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@127.0.0.1:55432/draftkuy?sslmode=disable" \
  go test -p 1 ./... -count=1

# Frontend typecheck & bundle build
pnpm --dir web run build

# Automated Docker Compose E2E smoke test
APP_PORT=18080 POSTGRES_PORT=55433 APP_URL=http://127.0.0.1:18080 \
  docker compose -p draftkuy-smoke up -d --build --wait
BASE_URL=http://127.0.0.1:18080 node scripts/smoke-e2e.mjs
docker compose -p draftkuy-smoke down -v
```

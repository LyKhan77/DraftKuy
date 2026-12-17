# DraftKuy Slice 1: Foundation, Auth & App Shell Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Membangun fondasi vertikal pertama DraftKuy yang dapat dijalankan secara end-to-end: bootstrap Go `1.27.5` + PostgreSQL `18` (`docker-compose.yml`), migrasi SQL `goose`, autentikasi `argon2id` + HTTP-only session cookie, onboarding `/setup` (Owner pertama), undangan tim tertutup 48 jam (`Owner` vs `Member`), keamanan CSRF/rate-limit, serta App Shell React `19` + Vite `8` + Tailwind `4` dengan token Dark/Light `DESIGN.md`, i18n `ID/EN`, dan halaman Settings fungsional.

**Architecture:** Aplikasi monolith single-binary Go (`net/http` stdlib, `pgx/v5`, `go:embed`) yang membungkus build React SPA dari `web/dist` dan berkomunikasi dengan PostgreSQL `18`. Semua data diisolasi oleh `workspace_id`, password di-hash dengan `argon2id`, dan seluruh mutasi HTTP dilindungi pemeriksaan `Origin` + cookie `HttpOnly SameSite=Lax`.

**Tech Stack:** Go `1.27.5`, PostgreSQL `18` (`postgres:18-alpine`), `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`, `golang.org/x/crypto/argon2`, React `19.3.x`, TypeScript, Vite `8.4.x` (`pnpm 12.29.0`), Tailwind CSS `4.3.x`, `motion/react`, `@tanstack/react-query`, `react-router-dom`.

**Spec Reference:** Tersinkron penuh dengan [2026-12-17-draftkuy-full-spec.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/specs/2026-12-17-draftkuy-full-spec.md) dan [2026-12-17-master-slice-roadmap.md](file:///D:/Occupation/Porto/DraftKuy/docs/superpowers/plans/2026-12-17-master-slice-roadmap.md).

**Shell Note (Windows PowerShell 5.1):** Semua perintah di plan ini memakai PowerShell syntax (`;` alih-alih `&&`).

---

## File Structure Map (Slice 1)

| File | Responsibility |
| :--- | :--- |
| `.gitignore` | Abaikan `.env`, `bin/`, `node_modules/`, `web/dist/`, data lokal |
| `.env.example` | Template env var (DB, `ENCRYPTION_KEY`, `APP_URL`, `PORT`) |
| `docker-compose.yml` | Container `postgres:18-alpine` untuk dev & pondasi prod |
| `go.mod` / `go.sum` | Modul Go `1.27.5` & dependency (`pgx/v5`, `goose/v3`, `x/crypto`) |
| `internal/config/config.go` | Parse env var & validasi fail-fast `ENCRYPTION_KEY` (32 byte) |
| `internal/db/db.go` | Koneksi pool `pgxpool` & runner migrasi `goose` ter-embed |
| `internal/db/migrations/00001_slice1_auth_workspace.sql` | Skema `workspaces`, `users`, `sessions`, `invitations` |
| `internal/auth/crypto.go` | `argon2id`, `AES-256-GCM`, generator token & hash SHA-256 |
| `internal/auth/types.go` | Model domain & `AppError` terstruktur |
| `internal/auth/service.go` | Logika `/setup`, login, logout, session, preferences, workspace, invite & team RBAC |
| `internal/httpapi/response.go` | Helper response JSON & pemetaan error kode terstruktur |
| `internal/httpapi/middleware.go` | Auth cookie, `RequireOwner`, `CSRFOriginCheck`, `LoginRateLimiter` |
| `internal/httpapi/auth_handlers.go` | Handler `/healthz`, setup, login/logout, `/me`, `/workspace` |
| `internal/httpapi/team_handlers.go` | Handler `/team`, `/team/invites`, `/invites/{token}/accept`, `/team/members/{id}` |
| `internal/httpapi/server.go` | Wiring route `net/http` + SPA fallback |
| `web/embed.go` | `//go:embed all:dist` + static/SPA file handler |
| `cmd/server/main.go` | Entrypoint binary Go (migrate, pool, graceful HTTP server) |
| `web/package.json`, `web/vite.config.ts`, `web/tsconfig.json`, `web/index.html` | Konfigurasi React 19 + Vite 8 + Tailwind 4 + Google Fonts (`Instrument Serif`, `Inter Tight`, `JetBrains Mono`) |
| `web/src/styles/tokens.css`, `web/src/index.css` | Token `DESIGN.md` (`[data-theme="dark"]` default + `[data-theme="light"]` Warm Gallery) |
| `web/src/i18n/id.json`, `web/src/i18n/en.json`, `web/src/i18n/index.tsx` | Kamus multi-bahasa `id` (default) & `en` + translator kode error API |
| `web/src/theme/ThemeProvider.tsx`, `web/src/lib/api.ts`, `web/src/hooks/useAuth.ts` | State tema, fetch client same-origin, & session query |
| `web/src/pages/SetupPage.tsx`, `LoginPage.tsx`, `InviteAcceptPage.tsx` | Alur onboarding, login, dan penerimaan undangan tim |
| `web/src/components/AppShell.tsx`, `web/src/pages/SettingsPage.tsx`, `PlaceholderPage.tsx` | Shell sidebar `248px` + topbar + Settings lengkap + placeholder Slice 2–3 |
| `web/src/App.tsx`, `web/src/main.tsx` | Routing terproteksi, `<MotionConfig reducedMotion="user">`, QueryClient |

---

### Task 1: Project Bootstrap, Git Init, Docker Compose (PostgreSQL 18) & Fail-Fast Config

**Files:**
- Create: `.gitignore`
- Create: `.env.example`
- Create: `docker-compose.yml`
- Create: `go.mod`
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Initialize git repo and Go module + base repo config files**

Run:
```powershell
git init
go mod init github.com/draftkuy/draftkuy
go mod edit -go=1.27.5
```
Expected: `go.mod` created with `module github.com/draftkuy/draftkuy` and `go 1.27.5`.

Write `.gitignore`:
```gitignore
.env
bin/
*.exe
web/node_modules/
web/dist/*
!web/dist/index.html
data/
.DS_Store
```

Write `.env.example`:
```env
APP_URL=http://localhost:8080
PORT=8080
DATABASE_URL=postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable
ENCRYPTION_KEY=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
STORAGE_DRIVER=local
DATA_DIR=./data
PUBLISHER_MODE=mock
```

Write `docker-compose.yml`:
```yaml
services:
  postgres:
    image: postgres:18-alpine
    container_name: draftkuy-postgres
    restart: unless-stopped
    environment:
      POSTGRES_USER: ${POSTGRES_USER:-draftkuy}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-draftkuy_dev_pass}
      POSTGRES_DB: ${POSTGRES_DB:-draftkuy}
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER:-draftkuy} -d ${POSTGRES_DB:-draftkuy}"]
      interval: 5s
      timeout: 3s
      retries: 10

volumes:
  pgdata:
```

- [ ] **Step 2: Write the failing test for `config.Load()`**

Write `internal/config/config_test.go`:
```go
package config

import (
	"errors"
	"testing"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://draftkuy:pass@localhost:5432/draftkuy?sslmode=disable")
	t.Setenv("ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	t.Setenv("APP_URL", "https://draftkuy.example.com")
	t.Setenv("PORT", "9090")
}

func TestLoadSuccess(t *testing.T) {
	setValidEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if cfg.Port != "9090" {
		t.Fatalf("expected port 9090, got %s", cfg.Port)
	}
	if !cfg.CookieSecure {
		t.Fatalf("expected CookieSecure true for https APP_URL")
	}
	if len(cfg.EncryptionKey) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(cfg.EncryptionKey))
	}
}

func TestLoadFailsFastOnMissingOrInvalidEncryptionKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://draftkuy:pass@localhost:5432/draftkuy?sslmode=disable")
	t.Setenv("ENCRYPTION_KEY", "")

	if _, err := Load(); !errors.Is(err, ErrMissingEncryptionKey) {
		t.Fatalf("expected ErrMissingEncryptionKey, got %v", err)
	}

	t.Setenv("ENCRYPTION_KEY", "short-key")
	if _, err := Load(); !errors.Is(err, ErrInvalidEncryptionKey) {
		t.Fatalf("expected ErrInvalidEncryptionKey, got %v", err)
	}
}

func TestLoadFailsFastOnMissingDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	if _, err := Load(); !errors.Is(err, ErrMissingDatabaseURL) {
		t.Fatalf("expected ErrMissingDatabaseURL, got %v", err)
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./internal/config -v`
Expected: FAIL (`package github.com/draftkuy/draftkuy/internal/config` missing `Load`, errors).

- [ ] **Step 4: Implement `internal/config/config.go`**

```go
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

var (
	ErrMissingDatabaseURL   = errors.New("DATABASE_URL is required")
	ErrMissingEncryptionKey = errors.New("ENCRYPTION_KEY is required (64 hex chars / 32 bytes)")
	ErrInvalidEncryptionKey = errors.New("ENCRYPTION_KEY must be 64 hex characters (32 bytes)")
)

type Config struct {
	AppURL        string
	Port          string
	DatabaseURL   string
	EncryptionKey []byte
	CookieSecure  bool
	StorageDriver string
	DataDir       string
	PublisherMode string
}

func Load() (Config, error) {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return Config{}, ErrMissingDatabaseURL
	}

	rawKey := strings.TrimSpace(os.Getenv("ENCRYPTION_KEY"))
	if rawKey == "" {
		return Config{}, ErrMissingEncryptionKey
	}
	key, err := hex.DecodeString(rawKey)
	if err != nil || len(key) != 32 {
		return Config{}, fmt.Errorf("%w", ErrInvalidEncryptionKey)
	}

	appURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/")
	if appURL == "" {
		appURL = "http://localhost:8080"
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	storageDriver := strings.TrimSpace(os.Getenv("STORAGE_DRIVER"))
	if storageDriver == "" {
		storageDriver = "local"
	}
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "./data"
	}
	pubMode := strings.TrimSpace(os.Getenv("PUBLISHER_MODE"))
	if pubMode == "" {
		pubMode = "mock"
	}

	return Config{
		AppURL:        appURL,
		Port:          port,
		DatabaseURL:   dbURL,
		EncryptionKey: key,
		CookieSecure:  strings.HasPrefix(strings.ToLower(appURL), "https://"),
		StorageDriver: storageDriver,
		DataDir:       dataDir,
		PublisherMode: pubMode,
	}, nil
}
```

- [ ] **Step 5: Run test to verify it passes and commit**

Run: `go test ./internal/config -v`
Expected: PASS (`TestLoadSuccess`, `TestLoadFailsFastOnMissingOrInvalidEncryptionKey`, `TestLoadFailsFastOnMissingDatabaseURL`).

```powershell
git add .gitignore .env.example docker-compose.yml go.mod internal/config/
git commit -m "chore: bootstrap Go 1.27.5 module, Postgres 18 compose, and fail-fast config"
```

---

### Task 2: PostgreSQL 18 Pool & Embedded `goose` SQL Migrations

**Files:**
- Create: `internal/db/migrations/00001_slice1_auth_workspace.sql`
- Create: `internal/db/db.go`
- Test: `internal/db/db_test.go`

- [ ] **Step 1: Fetch Go dependencies (`pgx/v5` and `goose/v3`)**

Run:
```powershell
go get github.com/jackc/pgx/v5@latest github.com/pressly/goose/v3@latest
```
Expected: `go.mod` and `go.sum` updated cleanly.

- [ ] **Step 2: Write the SQL migration `internal/db/migrations/00001_slice1_auth_workspace.sql`**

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

- [ ] **Step 3: Write the failing DB integration test `internal/db/db_test.go`**

```go
package db

import (
	"context"
	"os"
	"testing"
)

func TestMigrateAndOpenPool(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration test")
	}

	ctx := context.Background()
	if err := Migrate(ctx, dbURL); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	pool, err := OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("OpenPool failed: %v", err)
	}
	defer pool.Close()

	for _, tbl := range []string{"workspaces", "users", "sessions", "invitations"} {
		var exists bool
		err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, tbl).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("expected table %s to exist, err=%v exists=%v", tbl, err, exists)
		}
	}
}
```

- [ ] **Step 4: Run test to verify compilation fails before `db.go` exists**

Run: `go test ./internal/db -v`
Expected: FAIL (`undefined: Migrate`, `undefined: OpenPool`).

- [ ] **Step 5: Implement `internal/db/db.go`**

```go
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func OpenPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func Migrate(ctx context.Context, databaseURL string) error {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open sql db for migration: %w", err)
	}
	defer sqlDB.Close()

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.UpContext(ctx, sqlDB, "migrations"); err != nil {
		return fmt.Errorf("run goose migrations: %w", err)
	}
	return nil
}
```

- [ ] **Step 6: Start Docker Postgres 18 and run migration test**

Run:
```powershell
docker compose up -d postgres
$env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
go test ./internal/db -v
```
Expected: PASS (`TestMigrateAndOpenPool` passes and creates all 4 tables in Postgres 18).

```powershell
git add go.mod go.sum internal/db/
git commit -m "feat(db): add Postgres 18 pgxpool and embedded goose auth schema"
```

---

### Task 3: Crypto Primitives (`argon2id`, `AES-256-GCM`, Random Tokens)

**Files:**
- Create: `internal/auth/crypto.go`
- Test: `internal/auth/crypto_test.go`

- [ ] **Step 1: Fetch `golang.org/x/crypto` and write failing test `internal/auth/crypto_test.go`**

Run: `go get golang.org/x/crypto@latest`

Write `internal/auth/crypto_test.go`:
```go
package auth

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("DraftKuy-Secret-2026")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	ok, err := VerifyPassword("DraftKuy-Secret-2026", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password match, ok=%v err=%v", ok, err)
	}
	bad, err := VerifyPassword("wrong-password", hash)
	if err != nil || bad {
		t.Fatalf("expected mismatch to return false, bad=%v err=%v", bad, err)
	}
}

func TestEncryptDecryptAESGCM(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	secret := []byte("oauth-refresh-token-xyz")
	ct, err := Encrypt(key, secret)
	if err != nil {
		t.Fatalf("Encrypt error: %v", err)
	}
	if bytes.Equal(ct, secret) {
		t.Fatalf("ciphertext must not equal plaintext")
	}
	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatalf("Decrypt error: %v", err)
	}
	if !bytes.Equal(pt, secret) {
		t.Fatalf("expected %q, got %q", secret, pt)
	}
}

func TestGenerateOpaqueToken(t *testing.T) {
	raw1, hash1, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	raw2, hash2, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw1 == raw2 || bytes.Equal(hash1, hash2) {
		t.Fatalf("tokens must be random and unique")
	}
	if !bytes.Equal(HashToken(raw1), hash1) {
		t.Fatalf("HashToken must match generated hash")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/auth -v`
Expected: FAIL (`undefined: HashPassword`, `VerifyPassword`, `Encrypt`, `Decrypt`, `GenerateOpaqueToken`).

- [ ] **Step 3: Implement `internal/auth/crypto.go`**

```go
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    uint32 = 2
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
)

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum),
	), nil
}

func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("invalid argon2id hash format")
	}
	var mem, timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &timeCost, &threads); err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	actual := argon2.IDKey([]byte(password), salt, timeCost, mem, threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func Encrypt(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func Decrypt(key, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(ciphertext) < ns {
		return nil, errors.New("ciphertext too short")
	}
	return gcm.Open(nil, ciphertext[:ns], ciphertext[ns:], nil)
}

func GenerateOpaqueToken() (string, []byte, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
```

- [ ] **Step 4: Run tests and commit**

Run: `go test ./internal/auth -v`
Expected: PASS (3 tests pass).

```powershell
git add go.mod go.sum internal/auth/crypto.go internal/auth/crypto_test.go
git commit -m "feat(auth): add argon2id password hashing, AES-256-GCM, and opaque token crypto"
```

---

### Task 4: Auth, Initial Setup, Invite & Team Service

**Files:**
- Create: `internal/auth/types.go`
- Create: `internal/auth/service.go`
- Test: `internal/auth/service_test.go`

- [ ] **Step 1: Write `internal/auth/types.go`**

```go
package auth

import (
	"fmt"
	"net/http"
	"time"
)

type AppError struct {
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	Meta       map[string]any `json:"meta,omitempty"`
	Issues     any            `json:"issues,omitempty"`
	HTTPStatus int            `json:"-"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewError(status int, code, msg string, meta map[string]any) *AppError {
	return &AppError{HTTPStatus: status, Code: code, Message: msg, Meta: meta}
}

type Workspace struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Slug          string    `json:"slug"`
	Timezone      string    `json:"timezone"`
	DefaultLocale string    `json:"default_locale"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type User struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Locale      string    `json:"locale"`
	Theme       string    `json:"theme"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

type SessionUser struct {
	User      User      `json:"user"`
	Workspace Workspace `json:"workspace"`
}

type Invitation struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	Email       *string    `json:"email,omitempty"`
	Role        string     `json:"role"`
	ExpiresAt   time.Time  `json:"expires_at"`
	AcceptedAt  *time.Time `json:"accepted_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type SetupInput struct {
	WorkspaceName string `json:"workspace_name"`
	Timezone      string `json:"timezone"`
	Locale        string `json:"locale"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type PreferencesInput struct {
	Locale *string `json:"locale"`
	Theme  *string `json:"theme"`
}

type WorkspaceInput struct {
	Name          *string `json:"name"`
	Timezone      *string `json:"timezone"`
	DefaultLocale *string `json:"default_locale"`
}

type CreateInviteInput struct {
	Email string `json:"email"`
}

type AcceptInviteInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

const (
	SessionCookieName = "draftkuy_session"
	SessionTTL        = 14 * 24 * time.Hour
	InviteTTL         = 48 * time.Hour
	MinPasswordLen    = 10
)

func ErrSetupDone() *AppError {
	return NewError(http.StatusForbidden, "SETUP_COMPLETED", "Initial setup has already been completed", nil)
}
```

- [ ] **Step 2: Write the failing integration test `internal/auth/service_test.go`**

```go
package auth

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping service integration test")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `TRUNCATE TABLE invitations, sessions, users, workspaces RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestSetupLoginInviteAndPreferencesLifecycle(t *testing.T) {
	pool := openTestDB(t)
	svc := NewService(pool)
	ctx := context.Background()

	needs, err := svc.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("expected NeedsSetup true, got %v err=%v", needs, err)
	}

	ownerSess, ownerToken, err := svc.InitialSetup(ctx, SetupInput{
		WorkspaceName: "KopiKuy Studio",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@kopikuy.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatalf("InitialSetup failed: %v", err)
	}
	if ownerSess.User.Role != "owner" || ownerToken == "" {
		t.Fatalf("unexpected owner session: %+v", ownerSess)
	}

	// Second setup call must be locked
	_, _, err = svc.InitialSetup(ctx, SetupInput{
		WorkspaceName: "Evil",
		Name:          "Attacker",
		Email:         "evil@example.com",
		Password:      "StrongPass123",
	})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "SETUP_COMPLETED" {
		t.Fatalf("expected SETUP_COMPLETED, got %v", err)
	}

	// Create 48h single-use invite and accept as member
	inv, rawInvite, err := svc.CreateInvite(ctx, ownerSess.Workspace.ID, ownerSess.User.ID, CreateInviteInput{Email: "sinta@kopikuy.id"})
	if err != nil || inv.Role != "member" || rawInvite == "" {
		t.Fatalf("CreateInvite failed: %v", err)
	}

	memberSess, memberToken, err := svc.AcceptInvite(ctx, rawInvite, AcceptInviteInput{
		Name:     "Sinta",
		Email:    "sinta@kopikuy.id",
		Password: "MemberPass123",
	})
	if err != nil || memberSess.User.Role != "member" || memberToken == "" {
		t.Fatalf("AcceptInvite failed: %v", err)
	}

	// Reusing invite must fail
	if _, _, err := svc.AcceptInvite(ctx, rawInvite, AcceptInviteInput{
		Name:     "Dup",
		Email:    "dup@kopikuy.id",
		Password: "MemberPass123",
	}); err == nil {
		t.Fatalf("expected reused invite to fail")
	}

	// Update preferences
	en := "en"
	light := "light"
	updated, err := svc.UpdatePreferences(ctx, memberSess.User.ID, PreferencesInput{Locale: &en, Theme: &light})
	if err != nil || updated.Locale != "en" || updated.Theme != "light" {
		t.Fatalf("UpdatePreferences failed: %+v err=%v", updated, err)
	}

	// Authenticate + Logout
	if _, err := svc.Authenticate(ctx, memberToken); err != nil {
		t.Fatalf("Authenticate failed: %v", err)
	}
	if err := svc.Logout(ctx, memberToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.Authenticate(ctx, memberToken); err == nil {
		t.Fatalf("expected unauthenticated after logout")
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run:
```powershell
$env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
go test ./internal/auth -v
```
Expected: FAIL (`undefined: NewService`).

- [ ] **Step 4: Implement `internal/auth/service.go`**

```go
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

func validatePassword(password string) *AppError {
	if len(password) < MinPasswordLen {
		return NewError(http.StatusUnprocessableEntity, "VALIDATION_PASSWORD_SHORT", "Password must be at least 10 characters", map[string]any{"min": MinPasswordLen})
	}
	return nil
}

func validateEmail(email string) (string, *AppError) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return "", NewError(http.StatusUnprocessableEntity, "VALIDATION_EMAIL_INVALID", "Email is required", nil)
	}
	if _, err := mail.ParseAddress(norm); err != nil {
		return "", NewError(http.StatusUnprocessableEntity, "VALIDATION_EMAIL_INVALID", "Invalid email format", nil)
	}
	return norm, nil
}

func makeSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugNonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "workspace"
	}
	return s
}

func (s *Service) createSessionTx(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	raw, hash, err := GenerateOpaqueToken()
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, hash, time.Now().UTC().Add(SessionTTL),
	)
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) InitialSetup(ctx context.Context, in SetupInput) (*SessionUser, string, error) {
	email, emailErr := validateEmail(in.Email)
	if emailErr != nil {
		return nil, "", emailErr
	}
	if pwErr := validatePassword(in.Password); pwErr != nil {
		return nil, "", pwErr
	}
	name := strings.TrimSpace(in.Name)
	wsName := strings.TrimSpace(in.WorkspaceName)
	if name == "" || wsName == "" {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Workspace name and user name are required", nil)
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_TIMEZONE", "Invalid IANA timezone", nil)
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "id"
	}
	if locale != "id" && locale != "en" {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_LOCALE", "Locale must be id or en", nil)
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(90421001)`); err != nil {
		return nil, "", err
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&existing); err != nil {
		return nil, "", err
	}
	if existing > 0 {
		return nil, "", ErrSetupDone()
	}

	var ws Workspace
	err = tx.QueryRow(ctx,
		`INSERT INTO workspaces (name, slug, timezone, default_locale)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, name, slug, timezone, default_locale, created_at, updated_at`,
		wsName, makeSlug(wsName), tz, locale,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale, &ws.CreatedAt, &ws.UpdatedAt)
	if err != nil {
		return nil, "", err
	}

	var user User
	err = tx.QueryRow(ctx,
		`INSERT INTO users (workspace_id, email, name, password_hash, role, locale, theme)
		 VALUES ($1, $2, $3, $4, 'owner', $5, 'dark')
		 RETURNING id, workspace_id, email, name, role, locale, theme, is_active, created_at`,
		ws.ID, email, name, hash, locale,
	).Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt)
	if err != nil {
		return nil, "", err
	}

	rawToken, err := s.createSessionTx(ctx, tx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &SessionUser{User: user, Workspace: ws}, rawToken, nil
}

func (s *Service) Login(ctx context.Context, in LoginInput) (*SessionUser, string, error) {
	email, emailErr := validateEmail(in.Email)
	if emailErr != nil {
		return nil, "", NewError(http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "Invalid email or password", nil)
	}

	var user User
	var passwordHash string
	var ws Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.workspace_id, u.email, u.name, u.password_hash, u.role, u.locale, u.theme, u.is_active, u.created_at,
		        w.id, w.name, w.slug, w.timezone, w.default_locale, w.created_at, w.updated_at
		 FROM users u
		 JOIN workspaces w ON w.id = u.workspace_id
		 WHERE u.email = $1`,
		email,
	).Scan(
		&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &passwordHash, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt,
		&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale, &ws.CreatedAt, &ws.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", NewError(http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "Invalid email or password", nil)
		}
		return nil, "", err
	}
	if !user.IsActive {
		return nil, "", NewError(http.StatusForbidden, "AUTH_ACCOUNT_DISABLED", "Account is disabled", nil)
	}
	ok, err := VerifyPassword(in.Password, passwordHash)
	if err != nil || !ok {
		return nil, "", NewError(http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "Invalid email or password", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)
	rawToken, err := s.createSessionTx(ctx, tx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &SessionUser{User: user, Workspace: ws}, rawToken, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (*SessionUser, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Authentication required", nil)
	}
	var su SessionUser
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.workspace_id, u.email, u.name, u.role, u.locale, u.theme, u.is_active, u.created_at,
		        w.id, w.name, w.slug, w.timezone, w.default_locale, w.created_at, w.updated_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 JOIN workspaces w ON w.id = u.workspace_id
		 WHERE s.token_hash = $1 AND s.expires_at > NOW() AND u.is_active = TRUE`,
		HashToken(rawToken),
	).Scan(
		&su.User.ID, &su.User.WorkspaceID, &su.User.Email, &su.User.Name, &su.User.Role, &su.User.Locale, &su.User.Theme, &su.User.IsActive, &su.User.CreatedAt,
		&su.Workspace.ID, &su.Workspace.Name, &su.Workspace.Slug, &su.Workspace.Timezone, &su.Workspace.DefaultLocale, &su.Workspace.CreatedAt, &su.Workspace.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Session invalid or expired", nil)
		}
		return nil, err
	}
	return &su, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, HashToken(rawToken))
	return err
}

func (s *Service) UpdatePreferences(ctx context.Context, userID string, in PreferencesInput) (*User, error) {
	if in.Locale != nil && *in.Locale != "id" && *in.Locale != "en" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_LOCALE", "Locale must be id or en", nil)
	}
	if in.Theme != nil && *in.Theme != "dark" && *in.Theme != "light" && *in.Theme != "system" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_THEME", "Theme must be dark, light, or system", nil)
	}
	var user User
	err := s.pool.QueryRow(ctx,
		`UPDATE users
		 SET locale = COALESCE($2, locale),
		     theme = COALESCE($3, theme),
		     updated_at = NOW()
		 WHERE id = $1
		 RETURNING id, workspace_id, email, name, role, locale, theme, is_active, created_at`,
		userID, in.Locale, in.Theme,
	).Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Service) GetWorkspace(ctx context.Context, workspaceID string) (*Workspace, error) {
	var ws Workspace
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, slug, timezone, default_locale, created_at, updated_at FROM workspaces WHERE id = $1`,
		workspaceID,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale, &ws.CreatedAt, &ws.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

func (s *Service) UpdateWorkspace(ctx context.Context, workspaceID string, in WorkspaceInput) (*Workspace, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Workspace name cannot be empty", nil)
	}
	if in.Timezone != nil {
		if _, err := time.LoadLocation(strings.TrimSpace(*in.Timezone)); err != nil {
			return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_TIMEZONE", "Invalid IANA timezone", nil)
		}
	}
	if in.DefaultLocale != nil && *in.DefaultLocale != "id" && *in.DefaultLocale != "en" {
		return nil, NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_LOCALE", "Locale must be id or en", nil)
	}
	var ws Workspace
	err := s.pool.QueryRow(ctx,
		`UPDATE workspaces
		 SET name = COALESCE($2, name),
		     timezone = COALESCE($3, timezone),
		     default_locale = COALESCE($4, default_locale),
		     updated_at = NOW()
		 WHERE id = $1
		 RETURNING id, name, slug, timezone, default_locale, created_at, updated_at`,
		workspaceID, in.Name, in.Timezone, in.DefaultLocale,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale, &ws.CreatedAt, &ws.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

func (s *Service) CreateInvite(ctx context.Context, workspaceID, actorID string, in CreateInviteInput) (*Invitation, string, error) {
	var emailPtr *string
	if strings.TrimSpace(in.Email) != "" {
		norm, appErr := validateEmail(in.Email)
		if appErr != nil {
			return nil, "", appErr
		}
		emailPtr = &norm
	}
	raw, hash, err := GenerateOpaqueToken()
	if err != nil {
		return nil, "", err
	}
	var inv Invitation
	err = s.pool.QueryRow(ctx,
		`INSERT INTO invitations (workspace_id, email, role, token_hash, invited_by, expires_at)
		 VALUES ($1, $2, 'member', $3, $4, $5)
		 RETURNING id, workspace_id, email, role, expires_at, accepted_at, created_at`,
		workspaceID, emailPtr, hash, actorID, time.Now().UTC().Add(InviteTTL),
	).Scan(&inv.ID, &inv.WorkspaceID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	return &inv, raw, nil
}

func (s *Service) AcceptInvite(ctx context.Context, rawToken string, in AcceptInviteInput) (*SessionUser, string, error) {
	email, emailErr := validateEmail(in.Email)
	if emailErr != nil {
		return nil, "", emailErr
	}
	if pwErr := validatePassword(in.Password); pwErr != nil {
		return nil, "", pwErr
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, "", NewError(http.StatusUnprocessableEntity, "VALIDATION_REQUIRED", "Name is required", nil)
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)

	var invID, workspaceID string
	var restrictedEmail *string
	err = tx.QueryRow(ctx,
		`UPDATE invitations
		 SET accepted_at = NOW()
		 WHERE token_hash = $1 AND accepted_at IS NULL AND expires_at > NOW()
		 RETURNING id, workspace_id, email`,
		HashToken(rawToken),
	).Scan(&invID, &workspaceID, &restrictedEmail)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", NewError(http.StatusGone, "INVITE_INVALID_OR_EXPIRED", "Invitation is invalid, used, or expired", nil)
		}
		return nil, "", err
	}
	if restrictedEmail != nil && *restrictedEmail != email {
		return nil, "", NewError(http.StatusForbidden, "INVITE_EMAIL_MISMATCH", "Email does not match invitation", nil)
	}

	var user User
	err = tx.QueryRow(ctx,
		`INSERT INTO users (workspace_id, email, name, password_hash, role, locale, theme)
		 VALUES ($1, $2, $3, $4, 'member', (SELECT default_locale FROM workspaces WHERE id = $1), 'dark')
		 RETURNING id, workspace_id, email, name, role, locale, theme, is_active, created_at`,
		workspaceID, email, name, hash,
	).Scan(&user.ID, &user.WorkspaceID, &user.Email, &user.Name, &user.Role, &user.Locale, &user.Theme, &user.IsActive, &user.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, "", NewError(http.StatusConflict, "EMAIL_ALREADY_EXISTS", "Email already registered", nil)
		}
		return nil, "", fmt.Errorf("insert invited user: %w", err)
	}

	var ws Workspace
	err = tx.QueryRow(ctx,
		`SELECT id, name, slug, timezone, default_locale, created_at, updated_at FROM workspaces WHERE id = $1`,
		workspaceID,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Timezone, &ws.DefaultLocale, &ws.CreatedAt, &ws.UpdatedAt)
	if err != nil {
		return nil, "", err
	}

	rawSess, err := s.createSessionTx(ctx, tx, user.ID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &SessionUser{User: user, Workspace: ws}, rawSess, nil
}

func (s *Service) ListTeam(ctx context.Context, workspaceID string) ([]User, []Invitation, error) {
	uRows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, email, name, role, locale, theme, is_active, created_at
		 FROM users WHERE workspace_id = $1 ORDER BY created_at ASC`,
		workspaceID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer uRows.Close()

	users := make([]User, 0)
	for uRows.Next() {
		var u User
		if err := uRows.Scan(&u.ID, &u.WorkspaceID, &u.Email, &u.Name, &u.Role, &u.Locale, &u.Theme, &u.IsActive, &u.CreatedAt); err != nil {
			return nil, nil, err
		}
		users = append(users, u)
	}

	iRows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, email, role, expires_at, accepted_at, created_at
		 FROM invitations
		 WHERE workspace_id = $1 AND accepted_at IS NULL AND expires_at > NOW()
		 ORDER BY created_at DESC`,
		workspaceID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer iRows.Close()

	invites := make([]Invitation, 0)
	for iRows.Next() {
		var inv Invitation
		if err := iRows.Scan(&inv.ID, &inv.WorkspaceID, &inv.Email, &inv.Role, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt); err != nil {
			return nil, nil, err
		}
		invites = append(invites, inv)
	}
	return users, invites, nil
}

func (s *Service) RevokeInvite(ctx context.Context, workspaceID, inviteID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM invitations WHERE id = $1 AND workspace_id = $2`, inviteID, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NewError(http.StatusNotFound, "INVITE_NOT_FOUND", "Invitation not found", nil)
	}
	return nil
}

func (s *Service) SetMemberActive(ctx context.Context, workspaceID, actorID, memberID string, active bool) error {
	if actorID == memberID {
		return NewError(http.StatusUnprocessableEntity, "CANNOT_MODIFY_SELF", "Owner cannot disable themselves", nil)
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE users SET is_active = $3, updated_at = NOW()
		 WHERE id = $1 AND workspace_id = $2 AND role = 'member'`,
		memberID, workspaceID, active,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NewError(http.StatusNotFound, "MEMBER_NOT_FOUND", "Member not found", nil)
	}
	if !active {
		_, _ = s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, memberID)
	}
	return nil
}
```

- [ ] **Step 5: Run tests and commit**

Run:
```powershell
$env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
go test ./internal/auth -v
```
Expected: PASS (`TestSetupLoginInviteAndPreferencesLifecycle` passes).

```powershell
git add internal/auth/
git commit -m "feat(auth): implement setup, login, session, invites, and workspace RBAC service"
```

---

### Task 5: Security Middleware (Auth Cookie, RBAC, CSRF Origin, Login Rate Limiter)

**Files:**
- Create: `internal/httpapi/response.go`
- Create: `internal/httpapi/middleware.go`
- Test: `internal/httpapi/middleware_test.go`

- [ ] **Step 1: Write `internal/httpapi/response.go`**

```go
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/draftkuy/draftkuy/internal/auth"
)

type apiErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Meta    map[string]any `json:"meta,omitempty"`
	Issues  any            `json:"issues,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, err error) {
	var appErr *auth.AppError
	if errors.As(err, &appErr) {
		WriteJSON(w, appErr.HTTPStatus, map[string]any{
			"error": apiErrorBody{
				Code:    appErr.Code,
				Message: appErr.Message,
				Meta:    appErr.Meta,
				Issues:  appErr.Issues,
			},
		})
		return
	}
	WriteJSON(w, http.StatusInternalServerError, map[string]any{
		"error": apiErrorBody{
			Code:    "INTERNAL_ERROR",
			Message: "Unexpected server error",
		},
	})
}

func DecodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return auth.NewError(http.StatusBadRequest, "INVALID_JSON", "Invalid JSON request body", nil)
	}
	return nil
}
```

- [ ] **Step 2: Write the failing test `internal/httpapi/middleware_test.go`**

```go
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func TestCSRFOriginCheck(t *testing.T) {
	okHandler := CSRFOriginCheck("http://localhost:8080")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	// Cross-origin POST must fail 403
	req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", rec.Code)
	}

	// Same-origin POST must pass
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/posts", nil)
	req2.Header.Set("Origin", "http://localhost:8080")
	rec2 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for same-origin POST, got %d", rec2.Code)
	}

	// GET without Origin must pass
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	rec3 := httptest.NewRecorder()
	okHandler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for GET, got %d", rec3.Code)
	}
}

func TestLoginRateLimiter(t *testing.T) {
	rl := NewLoginRateLimiter(10, 15*time.Minute)
	key := "1.2.3.4|user@example.com"
	for i := 0; i < 10; i++ {
		if !rl.Allow(key) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		rl.RecordFailure(key)
	}
	if rl.Allow(key) {
		t.Fatalf("11th attempt must be rate limited")
	}
	rl.Reset(key)
	if !rl.Allow(key) {
		t.Fatalf("reset must clear limiter")
	}
}

func TestRequireOwner(t *testing.T) {
	h := RequireOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/team/invites", nil)
	ctx := withSessionUser(req.Context(), &auth.SessionUser{User: auth.User{ID: "u1", Role: "member"}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/team/invites", nil)
	ctx2 := withSessionUser(req2.Context(), &auth.SessionUser{User: auth.User{ID: "u2", Role: "owner"}})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2.WithContext(ctx2))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner, got %d", rec2.Code)
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./internal/httpapi -v`
Expected: FAIL (`undefined: CSRFOriginCheck`, `NewLoginRateLimiter`, `RequireOwner`).

- [ ] **Step 4: Implement `internal/httpapi/middleware.go`**

```go
package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

type ctxKey string

const sessionUserKey ctxKey = "sessionUser"

func withSessionUser(ctx context.Context, su *auth.SessionUser) context.Context {
	return context.WithValue(ctx, sessionUserKey, su)
}

func UserFromContext(ctx context.Context) (*auth.SessionUser, bool) {
	su, ok := ctx.Value(sessionUserKey).(*auth.SessionUser)
	return su, ok && su != nil
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func CSRFOriginCheck(appURL string) func(http.Handler) http.Handler {
	parsedApp, _ := url.Parse(appURL)
	allowedOrigin := strings.ToLower(parsedApp.Scheme + "://" + parsedApp.Host)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
			if origin != "" {
				if origin == allowedOrigin || strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") {
					next.ServeHTTP(w, r)
					return
				}
				WriteError(w, auth.NewError(http.StatusForbidden, "CSRF_ORIGIN_MISMATCH", "Cross-origin mutation blocked", nil))
				return
			}
			if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
				if u, err := url.Parse(ref); err == nil {
					refOrigin := strings.ToLower(u.Scheme + "://" + u.Host)
					if refOrigin == allowedOrigin || strings.HasPrefix(refOrigin, "http://localhost:") || strings.HasPrefix(refOrigin, "http://127.0.0.1:") {
						next.ServeHTTP(w, r)
						return
					}
				}
				WriteError(w, auth.NewError(http.StatusForbidden, "CSRF_ORIGIN_MISMATCH", "Cross-origin referer blocked", nil))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func AuthMiddleware(svc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(auth.SessionCookieName)
			if err != nil {
				WriteError(w, auth.NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Authentication required", nil))
				return
			}
			su, err := svc.Authenticate(r.Context(), cookie.Value)
			if err != nil {
				WriteError(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(withSessionUser(r.Context(), su)))
		})
	}
}

func RequireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		su, ok := UserFromContext(r.Context())
		if !ok {
			WriteError(w, auth.NewError(http.StatusUnauthorized, "AUTH_REQUIRED", "Authentication required", nil))
			return
		}
		if su.User.Role != "owner" {
			WriteError(w, auth.NewError(http.StatusForbidden, "FORBIDDEN_OWNER_ONLY", "Only workspace owners can perform this action", nil))
			return
		}
		next.ServeHTTP(w, r)
	})
}

type LoginRateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func NewLoginRateLimiter(limit int, window time.Duration) *LoginRateLimiter {
	return &LoginRateLimiter{
		limit:  limit,
		window: window,
		hits:   make(map[string][]time.Time),
	}
}

func (l *LoginRateLimiter) pruneLocked(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	list := l.hits[key]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = kept
	return kept
}

func (l *LoginRateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.pruneLocked(key, time.Now())
	return len(kept) < l.limit
}

func (l *LoginRateLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.pruneLocked(key, now)
	l.hits[key] = append(kept, now)
}

func (l *LoginRateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
```

- [ ] **Step 5: Run tests and commit**

Run: `go test ./internal/httpapi -v`
Expected: PASS (3 tests pass).

```powershell
git add internal/httpapi/response.go internal/httpapi/middleware.go internal/httpapi/middleware_test.go
git commit -m "feat(httpapi): add CSRF origin check, RBAC, auth middleware, and login rate limiter"
```

---

### Task 6: HTTP API Handlers (`/healthz`, Setup, Auth, Preferences, Workspace, Team) & Server Entrypoint

**Files:**
- Create: `internal/httpapi/auth_handlers.go`
- Create: `internal/httpapi/team_handlers.go`
- Create: `internal/httpapi/server.go`
- Create: `web/dist/index.html` (minimal placeholder so `go:embed` compiles before Vite build)
- Create: `web/embed.go`
- Create: `cmd/server/main.go`
- Test: `internal/httpapi/auth_handlers_test.go`

- [ ] **Step 1: Write placeholder `web/dist/index.html` and `web/embed.go`**

Write `web/dist/index.html`:
```html
<!doctype html>
<html lang="id">
  <head><meta charset="UTF-8" /><title>DraftKuy</title></head>
  <body><div id="root">DraftKuy frontend bundle not built yet.</div></body>
</html>
```

Write `web/embed.go`:
```go
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

func DistFS() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}

func SPAHandler(staticFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		if info, err := fs.Stat(staticFS, clean); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		indexBytes, err := fs.ReadFile(staticFS, "index.html")
		if err != nil {
			http.Error(w, "index.html missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexBytes)
	})
}
```

- [ ] **Step 2: Write `internal/httpapi/auth_handlers.go` and `internal/httpapi/team_handlers.go`**

Write `internal/httpapi/auth_handlers.go`:
```go
package httpapi

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	svc           *auth.Service
	pool          *pgxpool.Pool
	appURL        string
	cookieSecure  bool
	publisherMode string
	storageDriver string
	limiter       *LoginRateLimiter
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	if err := h.pool.Ping(r.Context()); err != nil {
		WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "db": "error"})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "db": "ok"})
}

func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := h.svc.NeedsSetup(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"needs_setup": needs})
}

func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	var in auth.SetupInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	su, rawToken, err := h.svc.InitialSetup(r.Context(), in)
	if err != nil {
		WriteError(w, err)
		return
	}
	h.setSessionCookie(w, rawToken)
	WriteJSON(w, http.StatusCreated, su)
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in auth.LoginInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	key := clientIP(r) + "|" + strings.ToLower(strings.TrimSpace(in.Email))
	if !h.limiter.Allow(key) {
		WriteError(w, auth.NewError(http.StatusTooManyRequests, "RATE_LIMITED", "Too many failed login attempts; try again later", nil))
		return
	}
	su, rawToken, err := h.svc.Login(r.Context(), in)
	if err != nil {
		h.limiter.RecordFailure(key)
		WriteError(w, err)
		return
	}
	h.limiter.Reset(key)
	h.setSessionCookie(w, rawToken)
	WriteJSON(w, http.StatusOK, su)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		_ = h.svc.Logout(r.Context(), c.Value)
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	WriteJSON(w, http.StatusOK, map[string]any{
		"user":           su.User,
		"workspace":      su.Workspace,
		"publisher_mode": h.publisherMode,
		"storage_driver": h.storageDriver,
	})
}

func (h *Handler) UpdatePreferences(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in auth.PreferencesInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	user, err := h.svc.UpdatePreferences(r.Context(), su.User.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	ws, err := h.svc.GetWorkspace(r.Context(), su.Workspace.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

func (h *Handler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in auth.WorkspaceInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	ws, err := h.svc.UpdateWorkspace(r.Context(), su.Workspace.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"workspace": ws, "updated_at": time.Now().UTC()})
}
```

Write `internal/httpapi/team_handlers.go`:
```go
package httpapi

import (
	"fmt"
	"net/http"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func (h *Handler) ListTeam(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	members, invites, err := h.svc.ListTeam(r.Context(), su.Workspace.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"members":     members,
		"invitations": invites,
	})
}

func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in auth.CreateInviteInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	inv, raw, err := h.svc.CreateInvite(r.Context(), su.Workspace.ID, su.User.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{
		"invitation": inv,
		"invite_url": fmt.Sprintf("%s/invite/%s", h.appURL, raw),
	})
}

func (h *Handler) RevokeInvite(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	if err := h.svc.RevokeInvite(r.Context(), su.Workspace.ID, id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	var body struct {
		IsActive bool `json:"is_active"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	if err := h.svc.SetMemberActive(r.Context(), su.Workspace.ID, su.User.ID, id, body.IsActive); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	var in auth.AcceptInviteInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	su, rawSess, err := h.svc.AcceptInvite(r.Context(), token, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	h.setSessionCookie(w, rawSess)
	WriteJSON(w, http.StatusCreated, su)
}
```

- [ ] **Step 3: Write `internal/httpapi/server.go` and `cmd/server/main.go`**

Write `internal/httpapi/server.go`:
```go
package httpapi

import (
	"io/fs"
	"net/http"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/web"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewServer(cfg config.Config, pool *pgxpool.Pool, svc *auth.Service, spaFS fs.FS) http.Handler {
	h := &Handler{
		svc:           svc,
		pool:          pool,
		appURL:        cfg.AppURL,
		cookieSecure:  cfg.CookieSecure,
		publisherMode: cfg.PublisherMode,
		storageDriver: cfg.StorageDriver,
		limiter:       NewLoginRateLimiter(10, 15*time.Minute),
	}

	mux := http.NewServeMux()
	authMW := AuthMiddleware(svc)
	ownerOnly := func(fn http.HandlerFunc) http.Handler {
		return authMW(RequireOwner(fn))
	}

	mux.HandleFunc("GET /healthz", h.Healthz)
	mux.HandleFunc("GET /api/v1/setup/status", h.SetupStatus)
	mux.HandleFunc("POST /api/v1/setup", h.Setup)
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", h.Logout)
	mux.HandleFunc("POST /api/v1/invites/{token}/accept", h.AcceptInvite)

	mux.Handle("GET /api/v1/me", authMW(http.HandlerFunc(h.Me)))
	mux.Handle("PATCH /api/v1/me/preferences", authMW(http.HandlerFunc(h.UpdatePreferences)))
	mux.Handle("GET /api/v1/workspace", authMW(http.HandlerFunc(h.GetWorkspace)))
	mux.Handle("PATCH /api/v1/workspace", ownerOnly(h.UpdateWorkspace))

	mux.Handle("GET /api/v1/team", ownerOnly(h.ListTeam))
	mux.Handle("POST /api/v1/team/invites", ownerOnly(h.CreateInvite))
	mux.Handle("DELETE /api/v1/team/invites/{id}", ownerOnly(h.RevokeInvite))
	mux.Handle("PATCH /api/v1/team/members/{id}", ownerOnly(h.UpdateMember))

	if spaFS != nil {
		mux.Handle("/", web.SPAHandler(spaFS))
	}

	return SecurityHeaders(CSRFOriginCheck(cfg.AppURL)(mux))
}
```

Write `cmd/server/main.go`:
```go
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/httpapi"
	"github.com/draftkuy/draftkuy/web"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := db.Migrate(ctx, cfg.DatabaseURL); err != nil {
		log.Fatalf("migration error: %v", err)
	}
	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database pool error: %v", err)
	}
	defer pool.Close()

	spaFS, err := web.DistFS()
	if err != nil {
		log.Fatalf("embedded web dist error: %v", err)
	}

	svc := auth.NewService(pool)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewServer(cfg, pool, svc, spaFS),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("DraftKuy listening on %s (APP_URL=%s)", srv.Addr, cfg.AppURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
```

- [ ] **Step 4: Write HTTP integration test `internal/httpapi/auth_handlers_test.go`**

```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/db"
)

func TestHTTPSetupAuthAndRBACFlow(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping HTTP integration test")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE TABLE invitations, sessions, users, workspaces RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{AppURL: "http://localhost:8080", Port: "8080", DatabaseURL: dbURL}
	h := NewServer(cfg, pool, auth.NewService(pool), nil)

	// 1. Setup status is true
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"needs_setup":true`) {
		t.Fatalf("unexpected setup status: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Complete /setup as Owner
	body := `{"workspace_name":"KopiKuy","timezone":"Asia/Jakarta","locale":"id","name":"Raka","email":"raka@kopikuy.id","password":"StrongPass123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 setup, got %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie on setup")
	}
	ownerCookie := cookies[0]

	// 3. Owner creates invite
	invReq := httptest.NewRequest(http.MethodPost, "/api/v1/team/invites", bytes.NewBufferString(`{"email":"member@kopikuy.id"}`))
	invReq.AddCookie(ownerCookie)
	invRec := httptest.NewRecorder()
	h.ServeHTTP(invRec, invReq)
	if invRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 invite, got %d %s", invRec.Code, invRec.Body.String())
	}
	var invResp struct {
		InviteURL string `json:"invite_url"`
	}
	if err := json.Unmarshal(invRec.Body.Bytes(), &invResp); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(invResp.InviteURL, "/invite/")
	token := parts[len(parts)-1]

	// 4. Member accepts invite
	accBody := `{"name":"Mila","email":"member@kopikuy.id","password":"MemberPass123"}`
	accRec := httptest.NewRecorder()
	h.ServeHTTP(accRec, httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/accept", bytes.NewBufferString(accBody)))
	if accRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 accept invite, got %d %s", accRec.Code, accRec.Body.String())
	}
	memberCookie := accRec.Result().Cookies()[0]

	// 5. Member calling Owner-only /api/v1/team must get 403
	teamReq := httptest.NewRequest(http.MethodGet, "/api/v1/team", nil)
	teamReq.AddCookie(memberCookie)
	teamRec := httptest.NewRecorder()
	h.ServeHTTP(teamRec, teamReq)
	if teamRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member on /team, got %d", teamRec.Code)
	}
}
```

- [ ] **Step 5: Run all Go tests and verify `go build ./cmd/server` succeeds**

Run:
```powershell
$env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
go test ./... -v
go build -o bin/draftkuy.exe ./cmd/server
```
Expected: All Go tests PASS and `bin/draftkuy.exe` builds cleanly.

```powershell
git add cmd/ web/embed.go web/dist/index.html internal/httpapi/
git commit -m "feat(api): add HTTP handlers, SPA embed, and server entrypoint"
```

---

### Task 7: Frontend Scaffold (`web/`), `DESIGN.md` Tokens & i18n (`id` Default + `en`)

**Files:**
- Create: `web/package.json`
- Create: `web/tsconfig.json`
- Create: `web/vite.config.ts`
- Create: `web/index.html`
- Create: `web/src/styles/tokens.css`
- Create: `web/src/index.css`
- Create: `web/src/i18n/id.json`
- Create: `web/src/i18n/en.json`
- Create: `web/src/i18n/index.tsx`
- Create: `web/src/theme/ThemeProvider.tsx`
- Create: `web/src/lib/api.ts`

- [ ] **Step 1: Initialize `web/package.json`, TypeScript, Vite 8 & Tailwind 4 configs**

Write `web/package.json`:
```json
{
  "name": "draftkuy-web",
  "private": true,
  "version": "0.1.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "preview": "vite preview"
  },
  "dependencies": {
    "@tanstack/react-query": "^5.90.0",
    "lucide-react": "^0.511.0",
    "motion": "^12.23.0",
    "react": "^19.3.0",
    "react-dom": "^19.3.0",
    "react-router-dom": "^7.6.0"
  },
  "devDependencies": {
    "@tailwindcss/vite": "^4.3.0",
    "@types/react": "^19.1.0",
    "@types/react-dom": "^19.1.0",
    "@vitejs/plugin-react": "^4.4.0",
    "tailwindcss": "^4.3.0",
    "typescript": "^5.8.0"
  }
}
```

Run:
```powershell
pnpm --dir web install
```
Expected: `web/node_modules` and `web/pnpm-lock.yaml` generated with zero peer errors.

Write `web/tsconfig.json`:
```json
{
  "compilerOptions": {
    "target": "ES2022",
    "useDefineForClassFields": true,
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx",
    "strict": true
  },
  "include": ["src"]
}
```

Write `web/vite.config.ts`:
```ts
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/healthz": "http://localhost:8080"
    }
  },
  build: {
    outDir: "dist",
    emptyOutDir: true
  }
});
```

Write `web/index.html`:
```html
<!doctype html>
<html lang="id" data-theme="dark">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>DraftKuy</title>
    <link rel="preconnect" href="https://fonts.googleapis.com" />
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin />
    <link href="https://fonts.googleapis.com/css2?family=Instrument+Serif:ital@0;1&family=Inter+Tight:wght@400;500;600&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet" />
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```

- [ ] **Step 2: Write `DESIGN.md` tokens (`web/src/styles/tokens.css` & `web/src/index.css`)**

Write `web/src/styles/tokens.css`:
```css
:root {
  --font-serif: "Instrument Serif", Georgia, serif;
  --font-sans: "Inter Tight", -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
  --font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, monospace;
  --ease-out: cubic-bezier(0.22, 1, 0.36, 1);
  --aura-pink: #ff4d8d;
  --aura-orange: #ff7a33;
}

[data-theme="dark"] {
  color-scheme: dark;
  --color-frame: #000000;
  --color-canvas: #101012;
  --color-surface: #18181b;
  --color-surface-alt: #141417;
  --color-surface-raised: rgba(255, 255, 255, 0.06);
  --color-surface-glass: rgba(20, 20, 23, 0.82);
  --color-ink: #f5f3ee;
  --color-ink-bright: #ffffff;
  --color-ink-soft: #c7c4bc;
  --color-ink-muted: #8e8e98;
  --color-primary: #f5f3ee;
  --color-on-primary: #101012;
  --color-hairline: rgba(255, 255, 255, 0.12);
  --color-hairline-soft: rgba(255, 255, 255, 0.08);
  --color-hairline-strong: rgba(255, 255, 255, 0.2);
  --color-status-green: #34d399;
  --color-tag-green: rgba(52, 211, 153, 0.14);
  --color-status-pink: #ff5c93;
  --color-tag-pink: rgba(255, 92, 147, 0.16);
  --color-status-amber: #f5b942;
  --color-tag-amber: rgba(245, 185, 66, 0.14);
  --aura-opacity: 0.18;
}

[data-theme="light"] {
  color-scheme: light;
  --color-frame: #eceae4;
  --color-canvas: #faf9f6;
  --color-surface: #ffffff;
  --color-surface-alt: #f3f1eb;
  --color-surface-raised: rgba(20, 20, 22, 0.05);
  --color-surface-glass: rgba(250, 249, 246, 0.88);
  --color-ink: #141416;
  --color-ink-bright: #0a0a0c;
  --color-ink-soft: #3f3f46;
  --color-ink-muted: #62626b;
  --color-primary: #141416;
  --color-on-primary: #faf9f6;
  --color-hairline: rgba(20, 20, 22, 0.12);
  --color-hairline-soft: rgba(20, 20, 22, 0.08);
  --color-hairline-strong: rgba(20, 20, 22, 0.2);
  --color-status-green: #0f8a5f;
  --color-tag-green: rgba(15, 138, 95, 0.11);
  --color-status-pink: #d62865;
  --color-tag-pink: rgba(214, 40, 101, 0.11);
  --color-status-amber: #a8640b;
  --color-tag-amber: rgba(168, 100, 11, 0.11);
  --aura-opacity: 0.09;
}
```

Write `web/src/index.css`:
```css
@import "tailwindcss";
@import "./styles/tokens.css";

* { box-sizing: border-box; }

::selection {
  background: var(--color-primary);
  color: var(--color-on-primary);
}

html, body, #root {
  margin: 0;
  padding: 0;
  height: 100%;
  background: var(--color-frame);
  color: var(--color-ink);
  font-family: var(--font-sans);
  -webkit-font-smoothing: antialiased;
}

.font-serif-display {
  font-family: var(--font-serif);
  font-weight: 400;
  letter-spacing: -0.025em;
}

.font-mono-data {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.btn-create-aura {
  background: linear-gradient(135deg, var(--aura-pink) 0%, var(--aura-orange) 100%);
  color: #101012;
}
```

- [ ] **Step 3: Write i18n dictionaries (`id.json`, `en.json`), `i18n/index.tsx`, `ThemeProvider.tsx`, and `lib/api.ts`**

Write `web/src/i18n/id.json`:
```json
{
  "brandSub": "Workspace Studio",
  "newDraft": "Buat Draf",
  "navBoard": "Papan Draf",
  "navCalendar": "Kalender",
  "navComposer": "Composer",
  "navMedia": "Media Library",
  "navSettings": "Pengaturan",
  "logout": "Keluar",
  "themeDark": "Dark",
  "themeLight": "Light",
  "themeSystem": "Sistem",
  "setupTitle": "Inisialisasi DraftKuy",
  "setupSubtitle": "Buat akun Owner dan workspace pertama untuk mulai menjadwalkan konten.",
  "loginTitle": "Masuk ke Studio",
  "loginSubtitle": "Gunakan akun tim yang sudah terdaftar di workspace ini.",
  "inviteTitle": "Gabung ke Workspace",
  "inviteSubtitle": "Lengkapi nama dan password (min. 10 karakter) untuk menerima undangan.",
  "labelWorkspaceName": "Nama Workspace",
  "labelTimezone": "Zona Waktu",
  "labelName": "Nama Lengkap",
  "labelEmail": "Email",
  "labelPassword": "Password",
  "btnCreateWorkspace": "Buat Workspace & Masuk",
  "btnLogin": "Masuk",
  "btnAcceptInvite": "Terima Undangan",
  "settingsTitle": "Pengaturan Workspace",
  "settingsSubtitle": "Kelola identitas workspace, preferensi pribadi, dan anggota tim.",
  "settingsWorkspaceSection": "Workspace & Zona Waktu",
  "settingsPrefsSection": "Preferensi Pribadi",
  "settingsTeamSection": "Anggota Tim & Undangan",
  "settingsSave": "Simpan Perubahan",
  "settingsSaved": "Perubahan tersimpan",
  "inviteCreateBtn": "Buat Link Undangan (48 Jam)",
  "inviteEmailPlaceholder": "Email rekan tim (opsional)",
  "inviteCopied": "Link undangan disalin",
  "memberDisable": "Nonaktifkan",
  "memberEnable": "Aktifkan",
  "inviteRevoke": "Cabut",
  "sliceSoonTitle": "Hadir di Slice Berikutnya",
  "sliceSoonBody": "Fondasi Auth, RBAC, Tema, dan Bahasa sudah aktif penuh. Fitur Board/Composer/Calendar akan dibuka di Slice 2–3.",
  "err_VALIDATION_PASSWORD_SHORT": "Password minimal 10 karakter.",
  "err_AUTH_INVALID_CREDENTIALS": "Email atau password salah.",
  "err_RATE_LIMITED": "Terlalu banyak percobaan login. Coba lagi nanti.",
  "err_INVITE_INVALID_OR_EXPIRED": "Link undangan tidak valid, sudah dipakai, atau kedaluwarsa.",
  "err_FORBIDDEN_OWNER_ONLY": "Aksi ini hanya tersedia untuk Owner.",
  "err_DEFAULT": "Terjadi kesalahan. Periksa input dan coba lagi."
}
```

Write `web/src/i18n/en.json`:
```json
{
  "brandSub": "Workspace Studio",
  "newDraft": "New Draft",
  "navBoard": "Draft Board",
  "navCalendar": "Calendar",
  "navComposer": "Composer",
  "navMedia": "Media Library",
  "navSettings": "Settings",
  "logout": "Log out",
  "themeDark": "Dark",
  "themeLight": "Light",
  "themeSystem": "System",
  "setupTitle": "Initialize DraftKuy",
  "setupSubtitle": "Create your first Owner account and workspace to start drafting.",
  "loginTitle": "Sign In to Studio",
  "loginSubtitle": "Use an invited team account in this workspace.",
  "inviteTitle": "Join Workspace",
  "inviteSubtitle": "Enter your name and a password (min. 10 chars) to accept this invitation.",
  "labelWorkspaceName": "Workspace Name",
  "labelTimezone": "Timezone",
  "labelName": "Full Name",
  "labelEmail": "Email",
  "labelPassword": "Password",
  "btnCreateWorkspace": "Create Workspace & Enter",
  "btnLogin": "Sign In",
  "btnAcceptInvite": "Accept Invitation",
  "settingsTitle": "Workspace Settings",
  "settingsSubtitle": "Manage workspace timezone, personal preferences, and team invitations.",
  "settingsWorkspaceSection": "Workspace & Timezone",
  "settingsPrefsSection": "Personal Preferences",
  "settingsTeamSection": "Team Members & Invitations",
  "settingsSave": "Save Changes",
  "settingsSaved": "Changes saved",
  "inviteCreateBtn": "Generate Invite Link (48h)",
  "inviteEmailPlaceholder": "Teammate email (optional)",
  "inviteCopied": "Invite link copied",
  "memberDisable": "Disable",
  "memberEnable": "Enable",
  "inviteRevoke": "Revoke",
  "sliceSoonTitle": "Arriving in Next Slice",
  "sliceSoonBody": "Auth, RBAC, Theme, and Multi-Language foundations are live. Board, Composer, and Calendar land in Slices 2–3.",
  "err_VALIDATION_PASSWORD_SHORT": "Password must be at least 10 characters.",
  "err_AUTH_INVALID_CREDENTIALS": "Invalid email or password.",
  "err_RATE_LIMITED": "Too many failed login attempts. Please try again later.",
  "err_INVITE_INVALID_OR_EXPIRED": "Invitation is invalid, already used, or expired.",
  "err_FORBIDDEN_OWNER_ONLY": "Only workspace owners can perform this action.",
  "err_DEFAULT": "Something went wrong. Please check your input."
}
```

Write `web/src/i18n/index.tsx`:
```tsx
import React, { createContext, useContext, useState } from "react";
import id from "./id.json";
import en from "./en.json";

export type Locale = "id" | "en";
type Dict = typeof id;
const DICTS: Record<Locale, Dict> = { id, en };

interface I18nCtx {
  locale: Locale;
  setLocale: (l: Locale) => void;
  t: (key: keyof Dict) => string;
  translateError: (code?: string, fallback?: string) => string;
}

const Ctx = createContext<I18nCtx | null>(null);

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(() => {
    const saved = localStorage.getItem("draftkuy_locale");
    return saved === "en" ? "en" : "id";
  });

  const setLocale = (l: Locale) => {
    setLocaleState(l);
    localStorage.setItem("draftkuy_locale", l);
    document.documentElement.lang = l;
  };

  const t = (key: keyof Dict) => DICTS[locale][key] ?? key;

  const translateError = (code?: string, fallback?: string) => {
    if (code) {
      const k = `err_${code}` as keyof Dict;
      if (DICTS[locale][k]) return DICTS[locale][k];
    }
    return fallback || DICTS[locale].err_DEFAULT;
  };

  return <Ctx.Provider value={{ locale, setLocale, t, translateError }}>{children}</Ctx.Provider>;
}

export function useI18n() {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useI18n must be used inside I18nProvider");
  return ctx;
}
```

Write `web/src/theme/ThemeProvider.tsx`:
```tsx
import React, { createContext, useContext, useEffect, useState } from "react";

export type ThemePref = "dark" | "light" | "system";

interface ThemeCtx {
  theme: ThemePref;
  resolved: "dark" | "light";
  setTheme: (t: ThemePref) => void;
}

const Ctx = createContext<ThemeCtx | null>(null);

export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [theme, setThemeState] = useState<ThemePref>(() => {
    const saved = localStorage.getItem("draftkuy_theme");
    return saved === "light" || saved === "system" ? saved : "dark";
  });
  const [systemDark, setSystemDark] = useState(() => window.matchMedia("(prefers-color-scheme: dark)").matches);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const resolved: "dark" | "light" = theme === "system" ? (systemDark ? "dark" : "light") : theme;

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", resolved);
  }, [resolved]);

  const setTheme = (next: ThemePref) => {
    setThemeState(next);
    localStorage.setItem("draftkuy_theme", next);
  };

  return <Ctx.Provider value={{ theme, resolved, setTheme }}>{children}</Ctx.Provider>;
}

export function useTheme() {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useTheme must be used inside ThemeProvider");
  return ctx;
}
```

Write `web/src/lib/api.ts`:
```ts
export class ApiError extends Error {
  code: string;
  status: number;
  meta?: Record<string, unknown>;
  issues?: unknown[];
  constructor(status: number, code: string, message: string, meta?: Record<string, unknown>, issues?: unknown[]) {
    super(message);
    this.status = status;
    this.code = code;
    this.meta = meta;
    this.issues = issues;
  }
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers || {})
    },
    ...init
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(
      res.status,
      data?.error?.code || "INTERNAL_ERROR",
      data?.error?.message || res.statusText,
      data?.error?.meta,
      data?.error?.issues
    );
  }
  return data as T;
}
```

- [ ] **Step 4: Verify TypeScript compiles cleanly**

Run: `pnpm --dir web exec tsc --noEmit`
Expected: Exit code 0 (zero TypeScript errors).

```powershell
git add web/
git commit -m "feat(web): scaffold React 19, Vite 8, Tailwind 4, DESIGN.md tokens, and ID/EN i18n"
```

---

### Task 8: Frontend Auth Pages (`/setup`, `/login`, `/invite/:token`) & Session Router

**Files:**
- Create: `web/src/hooks/useAuth.ts`
- Create: `web/src/pages/SetupPage.tsx`
- Create: `web/src/pages/LoginPage.tsx`
- Create: `web/src/pages/InviteAcceptPage.tsx`
- Create: `web/src/App.tsx`
- Create: `web/src/main.tsx`

- [ ] **Step 1: Write `web/src/hooks/useAuth.ts`**

```ts
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch, ApiError } from "../lib/api";

export interface User {
  id: string;
  workspace_id: string;
  email: string;
  name: string;
  role: "owner" | "member";
  locale: "id" | "en";
  theme: "dark" | "light" | "system";
  is_active: boolean;
}

export interface Workspace {
  id: string;
  name: string;
  slug: string;
  timezone: string;
  default_locale: "id" | "en";
}

export interface SessionData {
  user: User;
  workspace: Workspace;
  publisher_mode?: string;
  storage_driver?: string;
}

export function useSetupStatus() {
  return useQuery({
    queryKey: ["setup-status"],
    queryFn: () => apiFetch<{ needs_setup: boolean }>("/api/v1/setup/status"),
    staleTime: 30_000
  });
}

export function useSession(enabled = true) {
  return useQuery({
    queryKey: ["me"],
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        return await apiFetch<SessionData>("/api/v1/me");
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null;
        throw err;
      }
    }
  });
}

export function useAuthActions() {
  const qc = useQueryClient();
  const invalidateAuth = async () => {
    await qc.invalidateQueries({ queryKey: ["setup-status"] });
    await qc.invalidateQueries({ queryKey: ["me"] });
  };
  return { invalidateAuth };
}
```

- [ ] **Step 2: Write `SetupPage.tsx`, `LoginPage.tsx`, and `InviteAcceptPage.tsx`**

Write `web/src/pages/SetupPage.tsx`:
```tsx
import React, { useState } from "react";
import { useNavigate } from "react-router-dom";
import { motion } from "motion/react";
import { apiFetch, ApiError } from "../lib/api";
import { useI18n } from "../i18n";
import { useAuthActions } from "../hooks/useAuth";

export function SetupPage() {
  const { t, locale, setLocale, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();

  const [workspaceName, setWorkspaceName] = useState("");
  const [timezone, setTimezone] = useState("Asia/Jakarta");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await apiFetch("/api/v1/setup", {
        method: "POST",
        body: JSON.stringify({
          workspace_name: workspaceName,
          timezone,
          locale,
          name,
          email,
          password
        })
      });
      await invalidateAuth();
      navigate("/board", { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4" style={{ background: "var(--color-canvas)", color: "var(--color-ink)" }}>
      <motion.form
        initial={{ opacity: 0, y: 10 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.2 }}
        onSubmit={onSubmit}
        className="w-full max-w-md rounded-2xl p-7 grid gap-4"
        style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
      >
        <div className="flex items-center justify-between">
          <span className="font-mono-data text-xs uppercase tracking-wider" style={{ color: "var(--color-ink-muted)" }}>DraftKuy v0.1</span>
          <button type="button" onClick={() => setLocale(locale === "id" ? "en" : "id")} className="rounded-full px-3 py-1 text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
            {locale.toUpperCase()}
          </button>
        </div>
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("setupTitle")}</h1>
          <p className="text-sm mt-2 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("setupSubtitle")}</p>
        </div>

        {error && <div className="rounded-xl px-3 py-2 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

        <label className="grid gap-1.5 text-xs">
          <span>{t("labelWorkspaceName")}</span>
          <input required value={workspaceName} onChange={(e) => setWorkspaceName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelTimezone")}</span>
          <select value={timezone} onChange={(e) => setTimezone(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}>
            <option value="Asia/Jakarta">Asia/Jakarta (WIB)</option>
            <option value="Asia/Makassar">Asia/Makassar (WITA)</option>
            <option value="Asia/Jayapura">Asia/Jayapura (WIT)</option>
            <option value="UTC">UTC</option>
          </select>
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelName")}</span>
          <input required value={name} onChange={(e) => setName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelEmail")}</span>
          <input required type="email" value={email} onChange={(e) => setEmail(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelPassword")}</span>
          <input required minLength={10} type="password" value={password} onChange={(e) => setPassword(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>

        <button disabled={loading} type="submit" className="rounded-full h-11 font-medium text-sm cursor-pointer mt-1" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
          {t("btnCreateWorkspace")}
        </button>
      </motion.form>
    </div>
  );
}
```

Write `web/src/pages/LoginPage.tsx`:
```tsx
import React, { useState } from "react";
import { useNavigate } from "react-router-dom";
import { motion } from "motion/react";
import { apiFetch, ApiError } from "../lib/api";
import { useI18n } from "../i18n";
import { useAuthActions } from "../hooks/useAuth";

export function LoginPage() {
  const { t, locale, setLocale, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await apiFetch("/api/v1/auth/login", {
        method: "POST",
        body: JSON.stringify({ email, password })
      });
      await invalidateAuth();
      navigate("/board", { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4" style={{ background: "var(--color-canvas)", color: "var(--color-ink)" }}>
      <motion.form
        initial={{ opacity: 0, y: 10 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.2 }}
        onSubmit={onSubmit}
        className="w-full max-w-md rounded-2xl p-7 grid gap-4"
        style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
      >
        <div className="flex items-center justify-between">
          <span className="font-mono-data text-xs uppercase tracking-wider" style={{ color: "var(--color-ink-muted)" }}>DraftKuy</span>
          <button type="button" onClick={() => setLocale(locale === "id" ? "en" : "id")} className="rounded-full px-3 py-1 text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
            {locale.toUpperCase()}
          </button>
        </div>
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("loginTitle")}</h1>
          <p className="text-sm mt-2 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("loginSubtitle")}</p>
        </div>

        {error && <div className="rounded-xl px-3 py-2 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

        <label className="grid gap-1.5 text-xs">
          <span>{t("labelEmail")}</span>
          <input required type="email" value={email} onChange={(e) => setEmail(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelPassword")}</span>
          <input required type="password" value={password} onChange={(e) => setPassword(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>

        <button disabled={loading} type="submit" className="rounded-full h-11 font-medium text-sm cursor-pointer mt-1" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
          {t("btnLogin")}
        </button>
      </motion.form>
    </div>
  );
}
```

Write `web/src/pages/InviteAcceptPage.tsx`:
```tsx
import React, { useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { motion } from "motion/react";
import { apiFetch, ApiError } from "../lib/api";
import { useI18n } from "../i18n";
import { useAuthActions } from "../hooks/useAuth";

export function InviteAcceptPage() {
  const { token = "" } = useParams();
  const { t, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();

  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/accept`, {
        method: "POST",
        body: JSON.stringify({ name, email, password })
      });
      await invalidateAuth();
      navigate("/board", { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4" style={{ background: "var(--color-canvas)", color: "var(--color-ink)" }}>
      <motion.form
        initial={{ opacity: 0, y: 10 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.2 }}
        onSubmit={onSubmit}
        className="w-full max-w-md rounded-2xl p-7 grid gap-4"
        style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}
      >
        <div>
          <h1 className="font-serif-display text-4xl m-0">{t("inviteTitle")}</h1>
          <p className="text-sm mt-2 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("inviteSubtitle")}</p>
        </div>

        {error && <div className="rounded-xl px-3 py-2 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

        <label className="grid gap-1.5 text-xs">
          <span>{t("labelName")}</span>
          <input required value={name} onChange={(e) => setName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelEmail")}</span>
          <input required type="email" value={email} onChange={(e) => setEmail(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>
        <label className="grid gap-1.5 text-xs">
          <span>{t("labelPassword")}</span>
          <input required minLength={10} type="password" value={password} onChange={(e) => setPassword(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
        </label>

        <button disabled={loading} type="submit" className="rounded-full h-11 font-medium text-sm cursor-pointer mt-1" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
          {t("btnAcceptInvite")}
        </button>
      </motion.form>
    </div>
  );
}
```

---

### Task 9: App Shell (`DESIGN.md` 248px Collapsible Sidebar + Topbar) & Working Settings Page

**Files:**
- Create: `web/src/components/AppShell.tsx`
- Create: `web/src/pages/SettingsPage.tsx`
- Create: `web/src/pages/PlaceholderPage.tsx`
- Create: `web/src/App.tsx`
- Create: `web/src/main.tsx`

- [ ] **Step 1: Write `web/src/components/AppShell.tsx`, `PlaceholderPage.tsx`, and `SettingsPage.tsx`**

Write `web/src/components/AppShell.tsx`:
```tsx
import React, { useEffect, useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { Calendar, ChevronLeft, Globe, Image, LayoutGrid, LogOut, Menu, Moon, PenSquare, Plus, Settings, Sun } from "lucide-react";
import { SessionData, useAuthActions } from "../hooks/useAuth";
import { useI18n } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { apiFetch } from "../lib/api";

export function AppShell({ session }: { session: SessionData }) {
  const { t, locale, setLocale } = useI18n();
  const { resolved, setTheme } = useTheme();
  const { invalidateAuth } = useAuthActions();
  const navigate = useNavigate();

  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    if (session.user.locale !== locale) setLocale(session.user.locale);
    if (session.user.theme !== "system" && session.user.theme !== resolved) setTheme(session.user.theme);
  }, [session.user.id]);

  const toggleLocale = async () => {
    const next = locale === "id" ? "en" : "id";
    setLocale(next);
    await apiFetch("/api/v1/me/preferences", { method: "PATCH", body: JSON.stringify({ locale: next }) });
    await invalidateAuth();
  };

  const toggleTheme = async () => {
    const next = resolved === "dark" ? "light" : "dark";
    setTheme(next);
    await apiFetch("/api/v1/me/preferences", { method: "PATCH", body: JSON.stringify({ theme: next }) });
    await invalidateAuth();
  };

  const handleLogout = async () => {
    await apiFetch("/api/v1/auth/logout", { method: "POST" });
    await invalidateAuth();
    navigate("/login", { replace: true });
  };

  const navItems = [
    { to: "/board", label: t("navBoard"), icon: LayoutGrid },
    { to: "/calendar", label: t("navCalendar"), icon: Calendar },
    { to: "/composer", label: t("navComposer"), icon: PenSquare },
    { to: "/media", label: t("navMedia"), icon: Image },
    { to: "/settings", label: t("navSettings"), icon: Settings }
  ];

  return (
    <div className="flex gap-3 h-screen p-0 md:p-3 overflow-hidden" style={{ background: "var(--color-frame)" }}>
      <aside
        className={`fixed md:static inset-y-0 left-0 z-30 flex flex-col p-3 transition-all duration-200 md:rounded-[20px] ${collapsed ? "md:w-[72px]" : "w-[248px]"} ${mobileOpen ? "translate-x-0" : "-translate-x-full md:translate-x-0"}`}
        style={{ background: "var(--color-canvas)", border: "1px solid var(--color-hairline-soft)" }}
      >
        <div className="flex items-center justify-between px-1.5 pb-4">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-8 h-8 rounded-full grid place-items-center font-serif-display text-lg shrink-0" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline-strong)" }}>
              D
            </div>
            {!collapsed && (
              <div className="min-w-0">
                <div className="font-semibold text-sm truncate">DraftKuy</div>
                <div className="text-[11px] truncate" style={{ color: "var(--color-ink-muted)" }}>{t("brandSub")}</div>
              </div>
            )}
          </div>
          <button onClick={() => setCollapsed((c) => !c)} className="hidden md:grid w-8 h-8 rounded-full place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-muted)" }}>
            <ChevronLeft size={15} className={collapsed ? "rotate-180 transition-transform" : "transition-transform"} />
          </button>
        </div>

        <button
          onClick={() => { navigate("/composer"); setMobileOpen(false); }}
          className="btn-create-aura h-11 rounded-full font-semibold text-sm flex items-center justify-center gap-2 mb-4 cursor-pointer"
        >
          <Plus size={16} />
          {!collapsed && <span>{t("newDraft")}</span>}
        </button>

        <nav className="flex flex-col gap-1 flex-1">
          {navItems.map(({ to, label, icon: Icon }) => (
            <NavLink
              key={to}
              to={to}
              onClick={() => setMobileOpen(false)}
              className={`h-11 px-3.5 rounded-full flex items-center gap-3 text-sm font-medium transition-colors ${collapsed ? "justify-center px-0" : ""}`}
              style={({ isActive }) => isActive
                ? { background: "var(--color-primary)", color: "var(--color-on-primary)" }
                : { color: "var(--color-ink-muted)" }}
            >
              <Icon size={17} />
              {!collapsed && <span>{label}</span>}
            </NavLink>
          ))}
        </nav>

        <div className="pt-3 flex items-center gap-2.5" style={{ borderTop: "1px solid var(--color-hairline-soft)" }}>
          <div className="w-8 h-8 rounded-full grid place-items-center text-xs font-semibold shrink-0" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
            {session.user.name.slice(0, 2).toUpperCase()}
          </div>
          {!collapsed && (
            <div className="min-w-0 flex-1">
              <div className="text-xs font-medium truncate">{session.user.name}</div>
              <div className="text-[11px] uppercase font-mono-data" style={{ color: "var(--color-ink-muted)" }}>{session.user.role}</div>
            </div>
          )}
          <button onClick={handleLogout} title={t("logout")} className="w-8 h-8 rounded-full grid place-items-center cursor-pointer" style={{ color: "var(--color-ink-muted)" }}>
            <LogOut size={15} />
          </button>
        </div>
      </aside>

      <main className="flex-1 min-w-0 flex flex-col relative overflow-hidden md:rounded-[20px]" style={{ background: "var(--color-canvas)", border: "1px solid var(--color-hairline-soft)" }}>
        <div
          className="pointer-events-none absolute -top-36 -right-20 w-[520px] h-[320px] blur-3xl"
          style={{
            background: "radial-gradient(circle at 60% 40%, rgba(255,77,141,0.75), rgba(255,122,51,0.55) 45%, transparent 72%)",
            opacity: "var(--aura-opacity)"
          }}
        />

        <header className="h-16 px-4 md:px-6 flex items-center justify-between gap-3 relative z-10 shrink-0" style={{ borderBottom: "1px solid var(--color-hairline-soft)" }}>
          <div className="flex items-center gap-2.5">
            <button onClick={() => setMobileOpen((o) => !o)} className="md:hidden w-9 h-9 rounded-full grid place-items-center cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              <Menu size={16} />
            </button>
            <div className="h-8 px-3 rounded-full text-xs flex items-center gap-2" style={{ background: "var(--color-surface-raised)", border: "1px solid var(--color-hairline-soft)", color: "var(--color-ink-soft)" }}>
              <span>{session.workspace.name}</span>
              <span className="opacity-40">·</span>
              <span className="font-mono-data">{session.workspace.timezone}</span>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button onClick={toggleLocale} className="h-8 px-3 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              <Globe size={13} />
              <span>{locale.toUpperCase()}</span>
            </button>
            <button onClick={toggleTheme} className="h-8 px-3 rounded-full text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
              {resolved === "dark" ? <Moon size={13} /> : <Sun size={13} />}
              <span>{resolved === "dark" ? t("themeDark") : t("themeLight")}</span>
            </button>
          </div>
        </header>

        <div className="flex-1 overflow-y-auto p-4 md:p-6 relative z-10">
          <Outlet />
        </div>
      </main>
    </div>
  );
}
```

Write `web/src/pages/PlaceholderPage.tsx`:
```tsx
import React from "react";
import { useI18n } from "../i18n";

export function PlaceholderPage({ title }: { title: string }) {
  const { t } = useI18n();
  return (
    <div className="max-w-2xl">
      <h1 className="font-serif-display text-4xl m-0">{title}</h1>
      <div className="mt-6 rounded-2xl p-6" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
        <h2 className="text-base font-medium m-0">{t("sliceSoonTitle")}</h2>
        <p className="text-sm mt-2 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("sliceSoonBody")}</p>
      </div>
    </div>
  );
}
```

Write `web/src/pages/SettingsPage.tsx`:
```tsx
import React, { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch, ApiError } from "../lib/api";
import { SessionData, User, useAuthActions } from "../hooks/useAuth";
import { useI18n } from "../i18n";

interface InviteItem {
  id: string;
  email?: string;
  expires_at: string;
}

export function SettingsPage({ session }: { session: SessionData }) {
  const { t, translateError } = useI18n();
  const { invalidateAuth } = useAuthActions();
  const qc = useQueryClient();
  const isOwner = session.user.role === "owner";

  const [wsName, setWsName] = useState(session.workspace.name);
  const [timezone, setTimezone] = useState(session.workspace.timezone);
  const [inviteEmail, setInviteEmail] = useState("");
  const [latestInviteUrl, setLatestInviteUrl] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  const teamQuery = useQuery({
    queryKey: ["team"],
    enabled: isOwner,
    queryFn: () => apiFetch<{ members: User[]; invitations: InviteItem[] }>("/api/v1/team")
  });

  const saveWorkspace = async (e: React.FormEvent) => {
    e.preventDefault();
    setNotice("");
    setError("");
    try {
      await apiFetch("/api/v1/workspace", {
        method: "PATCH",
        body: JSON.stringify({ name: wsName, timezone })
      });
      await invalidateAuth();
      setNotice(t("settingsSaved"));
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
    }
  };

  const createInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      const res = await apiFetch<{ invite_url: string }>("/api/v1/team/invites", {
        method: "POST",
        body: JSON.stringify({ email: inviteEmail })
      });
      setLatestInviteUrl(res.invite_url);
      setInviteEmail("");
      await qc.invalidateQueries({ queryKey: ["team"] });
    } catch (err) {
      setError(err instanceof ApiError ? translateError(err.code, err.message) : t("err_DEFAULT"));
    }
  };

  const toggleMember = async (m: User) => {
    await apiFetch(`/api/v1/team/members/${m.id}`, {
      method: "PATCH",
      body: JSON.stringify({ is_active: !m.is_active })
    });
    await qc.invalidateQueries({ queryKey: ["team"] });
  };

  const revokeInvite = async (id: string) => {
    await apiFetch(`/api/v1/team/invites/${id}`, { method: "DELETE" });
    await qc.invalidateQueries({ queryKey: ["team"] });
  };

  return (
    <div className="max-w-4xl grid gap-6">
      <div>
        <h1 className="font-serif-display text-4xl m-0">{t("settingsTitle")}</h1>
        <p className="text-sm mt-1.5 mb-0" style={{ color: "var(--color-ink-muted)" }}>{t("settingsSubtitle")}</p>
      </div>

      {notice && <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-green)", color: "var(--color-status-green)" }}>{notice}</div>}
      {error && <div className="rounded-xl px-4 py-2.5 text-xs font-medium" style={{ background: "var(--color-tag-pink)", color: "var(--color-status-pink)" }}>{error}</div>}

      <form onSubmit={saveWorkspace} className="rounded-2xl p-5 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
        <h2 className="text-base font-medium m-0">{t("settingsWorkspaceSection")}</h2>
        <div className="grid md:grid-cols-2 gap-4">
          <label className="grid gap-1.5 text-xs">
            <span>{t("labelWorkspaceName")}</span>
            <input disabled={!isOwner} value={wsName} onChange={(e) => setWsName(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }} />
          </label>
          <label className="grid gap-1.5 text-xs">
            <span>{t("labelTimezone")}</span>
            <select disabled={!isOwner} value={timezone} onChange={(e) => setTimezone(e.target.value)} className="rounded-xl px-3 py-2.5 text-sm outline-none" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}>
              <option value="Asia/Jakarta">Asia/Jakarta (WIB)</option>
              <option value="Asia/Makassar">Asia/Makassar (WITA)</option>
              <option value="Asia/Jayapura">Asia/Jayapura (WIT)</option>
              <option value="UTC">UTC</option>
            </select>
          </label>
        </div>
        {isOwner && (
          <div>
            <button type="submit" className="h-9 px-5 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
              {t("settingsSave")}
            </button>
          </div>
        )}
      </form>

      {isOwner && (
        <div className="rounded-2xl p-5 grid gap-4" style={{ background: "var(--color-surface)", border: "1px solid var(--color-hairline)" }}>
          <h2 className="text-base font-medium m-0">{t("settingsTeamSection")}</h2>

          <form onSubmit={createInvite} className="flex flex-wrap gap-2">
            <input
              type="email"
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
              placeholder={t("inviteEmailPlaceholder")}
              className="flex-1 min-w-[220px] rounded-full px-4 py-2 text-sm outline-none"
              style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}
            />
            <button type="submit" className="h-9 px-4 rounded-full text-xs font-medium cursor-pointer" style={{ background: "var(--color-primary)", color: "var(--color-on-primary)" }}>
              {t("inviteCreateBtn")}
            </button>
          </form>

          {latestInviteUrl && (
            <div className="rounded-xl p-3 text-xs font-mono-data break-all" style={{ background: "var(--color-surface-alt)", border: "1px solid var(--color-hairline)" }}>
              {latestInviteUrl}
            </div>
          )}

          <div className="grid gap-2">
            {teamQuery.data?.members.map((m) => (
              <div key={m.id} className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5" style={{ border: "1px solid var(--color-hairline-soft)" }}>
                <div>
                  <div className="text-sm font-medium">{m.name} <span className="font-mono-data text-[11px] opacity-60">({m.role})</span></div>
                  <div className="text-xs" style={{ color: "var(--color-ink-muted)" }}>{m.email}</div>
                </div>
                {m.role === "member" && (
                  <button onClick={() => toggleMember(m)} className="h-7 px-3 rounded-full text-xs cursor-pointer" style={{ border: "1px solid var(--color-hairline)" }}>
                    {m.is_active ? t("memberDisable") : t("memberEnable")}
                  </button>
                )}
              </div>
            ))}

            {teamQuery.data?.invitations.map((inv) => (
              <div key={inv.id} className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2" style={{ border: "1px dashed var(--color-hairline)" }}>
                <div className="text-xs" style={{ color: "var(--color-ink-muted)" }}>
                  Invite: {inv.email || "Any email"} · Exp {new Date(inv.expires_at).toLocaleString()}
                </div>
                <button onClick={() => revokeInvite(inv.id)} className="h-7 px-3 rounded-full text-xs cursor-pointer" style={{ color: "var(--color-status-pink)", border: "1px solid var(--color-tag-pink)" }}>
                  {t("inviteRevoke")}
                </button>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
```

- [ ] **Step 2: Write `web/src/App.tsx` and `web/src/main.tsx`**

Write `web/src/App.tsx`:
```tsx
import React from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { MotionConfig } from "motion/react";
import { useSession, useSetupStatus } from "./hooks/useAuth";
import { SetupPage } from "./pages/SetupPage";
import { LoginPage } from "./pages/LoginPage";
import { InviteAcceptPage } from "./pages/InviteAcceptPage";
import { AppShell } from "./components/AppShell";
import { PlaceholderPage } from "./pages/PlaceholderPage";
import { SettingsPage } from "./pages/SettingsPage";
import { useI18n } from "./i18n";

function ProtectedRoutes() {
  const { t } = useI18n();
  const setup = useSetupStatus();
  const needsSetup = setup.data?.needs_setup === true;
  const session = useSession(setup.isSuccess && !needsSetup);

  if (setup.isLoading || (!needsSetup && session.isLoading)) {
    return <div className="min-h-screen grid place-items-center text-sm" style={{ background: "var(--color-canvas)", color: "var(--color-ink-muted)" }}>Loading...</div>;
  }

  return (
    <Routes>
      <Route path="/setup" element={needsSetup ? <SetupPage /> : <Navigate to="/login" replace />} />
      <Route path="/invite/:token" element={<InviteAcceptPage />} />
      <Route path="/login" element={needsSetup ? <Navigate to="/setup" replace /> : session.data ? <Navigate to="/board" replace /> : <LoginPage />} />

      {needsSetup && <Route path="*" element={<Navigate to="/setup" replace />} />}
      {!needsSetup && !session.data && <Route path="*" element={<Navigate to="/login" replace />} />}

      {session.data && (
        <Route element={<AppShell session={session.data} />}>
          <Route path="/board" element={<PlaceholderPage title={t("navBoard")} />} />
          <Route path="/calendar" element={<PlaceholderPage title={t("navCalendar")} />} />
          <Route path="/composer" element={<PlaceholderPage title={t("navComposer")} />} />
          <Route path="/media" element={<PlaceholderPage title={t("navMedia")} />} />
          <Route path="/settings" element={<SettingsPage session={session.data} />} />
          <Route path="*" element={<Navigate to="/board" replace />} />
        </Route>
      )}
    </Routes>
  );
}

export function App() {
  return (
    <MotionConfig reducedMotion="user">
      <BrowserRouter>
        <ProtectedRoutes />
      </BrowserRouter>
    </MotionConfig>
  );
}
```

Write `web/src/main.tsx`:
```tsx
import React from "react";
import ReactDOM from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "./theme/ThemeProvider";
import { I18nProvider } from "./i18n";
import { App } from "./App";
import "./index.css";

const queryClient = new QueryClient();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <I18nProvider>
          <App />
        </I18nProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </React.StrictMode>
);
```

- [ ] **Step 3: Build frontend and commit**

Run:
```powershell
pnpm --dir web run build
```
Expected: `web/dist/` built cleanly with zero TypeScript or Vite errors.

```powershell
git add web/
git commit -m "feat(web): implement auth pages, DESIGN.md AppShell, and Owner/Member Settings"
```

---

### Task 10: End-to-End Slice 1 Verification & Single-Binary Smoke Test

**Files:**
- Verify full repository integration without modifying code unless fixes are needed.

- [ ] **Step 1: Run full Go unit & Postgres 18 integration test suite**

Run:
```powershell
docker compose up -d postgres
$env:TEST_DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
go test -race ./... -v
```
Expected: All packages (`config`, `db`, `auth`, `httpapi`) PASS cleanly.

- [ ] **Step 2: Build the single binary embedding the production React bundle**

Run:
```powershell
pnpm --dir web run build
go build -o bin/draftkuy.exe ./cmd/server
```
Expected: `bin/draftkuy.exe` compiled cleanly and contains `web/dist/`.

- [ ] **Step 3: Start binary and smoke-test `/healthz`, SPA routing, `/setup`, and auth**

Run in PowerShell:
```powershell
$env:DATABASE_URL="postgres://draftkuy:draftkuy_dev_pass@localhost:5432/draftkuy?sslmode=disable"
$env:ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
$env:APP_URL="http://localhost:8080"
$env:PORT="8080"
$proc = Start-Process -FilePath ".\bin\draftkuy.exe" -PassThru -NoNewWindow
Start-Sleep -Seconds 2
try {
  Invoke-RestMethod -Uri "http://localhost:8080/healthz"
  (Invoke-WebRequest -Uri "http://localhost:8080/setup" -UseBasicParsing).StatusCode
} finally {
  Stop-Process -Id $proc.Id -Force
}
```
Expected:
- `GET /healthz` returns `ok: True, db: ok`.
- `GET /setup` returns HTTP `200` serving the embedded React SPA `index.html`.

- [ ] **Step 4: Manual browser check (optional quick sanity check)**

Run `.\bin\draftkuy.exe` with env vars set, open `http://localhost:8080` in browser:
1. Confirm redirect to `/setup` → create Owner & Workspace (`Asia/Jakarta`, `id`).
2. Confirm redirect to `/board`, toggle `Dark ↔ Light` and `ID ↔ EN`, navigate to `/settings`, generate 48h invite link, accept in Incognito window as `Member`, and verify `Member` does not see Owner-only team management.

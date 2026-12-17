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

func TestLoadS3ConfigValidation(t *testing.T) {
	setValidEnv(t)
	t.Setenv("STORAGE_DRIVER", "s3")
	t.Setenv("S3_BUCKET", "")
	if _, err := Load(); !errors.Is(err, ErrInvalidS3Config) {
		t.Fatalf("expected ErrInvalidS3Config, got %v", err)
	}

	t.Setenv("S3_BUCKET", "draftkuy-media")
	t.Setenv("S3_ACCESS_KEY", "key")
	t.Setenv("S3_SECRET_KEY", "secret")
	t.Setenv("S3_ENDPOINT", "https://r2.example.com")
	t.Setenv("S3_PUBLIC_BASE_URL", "https://cdn.example.com/")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if cfg.S3Region != "auto" || cfg.S3PublicBaseURL != "https://cdn.example.com" {
		t.Fatalf("unexpected s3 config: %+v", cfg)
	}
}

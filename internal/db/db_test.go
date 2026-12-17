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

	for _, tbl := range []string{
		"workspaces", "users", "sessions", "invitations",
		"social_accounts", "media_assets", "posts", "post_media", "post_targets",
		"publish_logs", "notifications",
	} {
		var exists bool
		err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, tbl).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("expected table %s to exist, err=%v exists=%v", tbl, err, exists)
		}
	}
}

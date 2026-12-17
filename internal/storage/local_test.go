package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"testing"
	"time"
)

func TestLocalStoragePutOpenDeleteAndSignedURL(t *testing.T) {
	dir := t.TempDir()
	encKey := []byte("0123456789abcdef0123456789abcdef")
	store, err := NewLocal(dir, "https://draftkuy.example.com", encKey)
	if err != nil {
		t.Fatalf("NewLocal failed: %v", err)
	}
	if store.Driver() != "local" {
		t.Fatalf("expected driver local, got %s", store.Driver())
	}

	ctx := context.Background()
	key := "ws-1/2026/12/sample.png"
	payload := []byte("hello-draftkuy-media-bytes")

	res, err := store.PutStream(ctx, key, "image/png", bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatalf("PutStream failed: %v", err)
	}
	if res.SizeBytes != int64(len(payload)) || res.StorageKey != key {
		t.Fatalf("unexpected PutResult: %+v", res)
	}

	// Open and verify Seek + Read
	rc, info, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if info.Size() != int64(len(payload)) {
		_ = rc.Close()
		t.Fatalf("expected size %d, got %d", len(payload), info.Size())
	}
	if _, err := rc.Seek(6, io.SeekStart); err != nil {
		_ = rc.Close()
		t.Fatalf("Seek failed: %v", err)
	}
	tail, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || string(tail) != "draftkuy-media-bytes" {
		t.Fatalf("unexpected seek read: %q err=%v", tail, err)
	}

	// Path traversal rejected
	if _, err := store.PutStream(ctx, "../escape.png", "image/png", bytes.NewReader(payload), -1); !errors.Is(err, ErrInvalidStorageKey) {
		t.Fatalf("expected ErrInvalidStorageKey, got %v", err)
	}

	// Signed URL validation
	rawURL, err := store.PublicOrSignedURL(ctx, key, 2*time.Hour)
	if err != nil {
		t.Fatalf("PublicOrSignedURL failed: %v", err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	if !store.VerifySignedURL(key, q.Get("exp"), q.Get("sig"), time.Now().UTC()) {
		t.Fatalf("expected signature verification to pass for %s", rawURL)
	}
	if store.VerifySignedURL(key, q.Get("exp"), "0000", time.Now().UTC()) {
		t.Fatalf("expected tampered signature to fail")
	}
	if store.VerifySignedURL(key, q.Get("exp"), q.Get("sig"), time.Now().UTC().Add(3*time.Hour)) {
		t.Fatalf("expected expired URL to fail")
	}

	// Delete & idempotent re-delete
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("idempotent Delete failed: %v", err)
	}
	if _, _, err := store.Open(ctx, key); err == nil {
		t.Fatalf("expected Open after Delete to fail")
	}
}

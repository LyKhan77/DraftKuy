package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"time"
)

var (
	ErrInvalidStorageKey = errors.New("invalid storage key")
	ErrNotLocal          = errors.New("open seekable file is only supported on local storage")
)

type PutResult struct {
	StorageKey string
	PublicURL  string
	SizeBytes  int64
}

type StorageProvider interface {
	Driver() string
	PutStream(ctx context.Context, key, contentType string, r io.Reader, sizeHint int64) (PutResult, error)
	Open(ctx context.Context, key string) (io.ReadSeekCloser, os.FileInfo, error)
	Delete(ctx context.Context, key string) error
	PublicOrSignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// CleanStorageKey normalizes a forward-slash key and rejects traversal or empty segments.
func CleanStorageKey(raw string) (string, error) {
	if strings.Contains(raw, "\\") || strings.ContainsRune(raw, '\x00') {
		return "", ErrInvalidStorageKey
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return "", ErrInvalidStorageKey
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", ErrInvalidStorageKey
		}
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", ErrInvalidStorageKey
	}
	return cleaned, nil
}

package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type LocalProvider struct {
	mediaRoot  string
	appURL     string
	signingKey []byte
}

func NewLocal(dataDir, appURL string, encryptionKey []byte) (*LocalProvider, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("DATA_DIR is required for local storage")
	}
	if len(encryptionKey) < 16 {
		return nil, errors.New("encryption key is required for local signed URLs")
	}
	mediaRoot := filepath.Join(dataDir, "media")
	if err := os.MkdirAll(mediaRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create media root: %w", err)
	}
	mac := hmac.New(sha256.New, encryptionKey)
	_, _ = mac.Write([]byte("draftkuy-media-signing-v1"))
	return &LocalProvider{
		mediaRoot:  mediaRoot,
		appURL:     strings.TrimRight(strings.TrimSpace(appURL), "/"),
		signingKey: mac.Sum(nil),
	}, nil
}

func (l *LocalProvider) Driver() string { return "local" }

func (l *LocalProvider) resolvePath(key string) (string, string, error) {
	clean, err := CleanStorageKey(key)
	if err != nil {
		return "", "", err
	}
	return clean, filepath.Join(l.mediaRoot, filepath.FromSlash(clean)), nil
}

func (l *LocalProvider) PutStream(ctx context.Context, key, _ string, r io.Reader, _ int64) (PutResult, error) {
	if err := ctx.Err(); err != nil {
		return PutResult{}, err
	}
	clean, destPath, err := l.resolvePath(key)
	if err != nil {
		return PutResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return PutResult{}, fmt.Errorf("mkdir parent: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".upload-*")
	if err != nil {
		return PutResult{}, fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	n, err := io.Copy(tmp, r)
	if err != nil {
		cleanup()
		return PutResult{}, fmt.Errorf("write temp stream: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return PutResult{}, fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		_ = os.Remove(tmpName)
		return PutResult{}, fmt.Errorf("atomic rename: %w", err)
	}
	return PutResult{
		StorageKey: clean,
		SizeBytes:  n,
	}, nil
}

func (l *LocalProvider) Open(ctx context.Context, key string) (io.ReadSeekCloser, os.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	_, destPath, err := l.resolvePath(key)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(destPath)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

func (l *LocalProvider) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, destPath, err := l.resolvePath(key)
	if err != nil {
		return err
	}
	err = os.Remove(destPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (l *LocalProvider) sign(cleanKey string, expUnix int64) []byte {
	mac := hmac.New(sha256.New, l.signingKey)
	_, _ = mac.Write([]byte(fmt.Sprintf("%s|%d", cleanKey, expUnix)))
	return mac.Sum(nil)
}

func (l *LocalProvider) PublicOrSignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	clean, _, err := l.resolvePath(key)
	if err != nil {
		return "", err
	}
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	exp := time.Now().UTC().Add(ttl).Unix()
	sig := hex.EncodeToString(l.sign(clean, exp))
	q := url.Values{}
	q.Set("exp", strconv.FormatInt(exp, 10))
	q.Set("sig", sig)
	return fmt.Sprintf("%s/media/files/%s?%s", l.appURL, clean, q.Encode()), nil
}

func (l *LocalProvider) VerifySignedURL(key, expStr, sigHex string, now time.Time) bool {
	clean, err := CleanStorageKey(key)
	if err != nil {
		return false
	}
	exp, err := strconv.ParseInt(strings.TrimSpace(expStr), 10, 64)
	if err != nil || now.UTC().Unix() > exp {
		return false
	}
	gotSig, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(gotSig) == 0 {
		return false
	}
	expected := l.sign(clean, exp)
	return hmac.Equal(gotSig, expected)
}

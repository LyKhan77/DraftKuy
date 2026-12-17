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
	ErrInvalidS3Config      = errors.New("S3_BUCKET, S3_ACCESS_KEY, and S3_SECRET_KEY are required when STORAGE_DRIVER=s3")
)

type Config struct {
	AppURL          string
	Port            string
	DatabaseURL     string
	EncryptionKey   []byte
	CookieSecure    bool
	StorageDriver   string
	DataDir         string
	S3Endpoint      string
	S3Bucket        string
	S3Region        string
	S3AccessKey     string
	S3SecretKey     string
	S3PublicBaseURL string
	PublisherMode      string
	XClientID          string
	XClientSecret      string
	InstagramAppID     string
	InstagramAppSecret string
	TikTokClientKey    string
	TikTokClientSecret string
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
	storageDriver := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if storageDriver == "" {
		storageDriver = "local"
	}
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "./data"
	}
	s3Region := strings.TrimSpace(os.Getenv("S3_REGION"))
	if s3Region == "" {
		s3Region = "auto"
	}
	s3Bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	s3AccessKey := strings.TrimSpace(os.Getenv("S3_ACCESS_KEY"))
	s3SecretKey := strings.TrimSpace(os.Getenv("S3_SECRET_KEY"))
	s3Endpoint := strings.TrimRight(strings.TrimSpace(os.Getenv("S3_ENDPOINT")), "/")
	s3PublicBase := strings.TrimRight(strings.TrimSpace(os.Getenv("S3_PUBLIC_BASE_URL")), "/")
	if storageDriver == "s3" && (s3Bucket == "" || s3AccessKey == "" || s3SecretKey == "") {
		return Config{}, ErrInvalidS3Config
	}

	pubMode := strings.ToLower(strings.TrimSpace(os.Getenv("PUBLISHER_MODE")))
	if pubMode == "" {
		pubMode = "mock"
	}

	return Config{
		AppURL:          appURL,
		Port:            port,
		DatabaseURL:     dbURL,
		EncryptionKey:   key,
		CookieSecure:    strings.HasPrefix(strings.ToLower(appURL), "https://"),
		StorageDriver:   storageDriver,
		DataDir:         dataDir,
		S3Endpoint:      s3Endpoint,
		S3Bucket:        s3Bucket,
		S3Region:        s3Region,
		S3AccessKey:     s3AccessKey,
		S3SecretKey:     s3SecretKey,
		S3PublicBaseURL: s3PublicBase,
		PublisherMode:      pubMode,
		XClientID:          strings.TrimSpace(os.Getenv("X_CLIENT_ID")),
		XClientSecret:      strings.TrimSpace(os.Getenv("X_CLIENT_SECRET")),
		InstagramAppID:     strings.TrimSpace(os.Getenv("INSTAGRAM_APP_ID")),
		InstagramAppSecret: strings.TrimSpace(os.Getenv("INSTAGRAM_APP_SECRET")),
		TikTokClientKey:    strings.TrimSpace(os.Getenv("TIKTOK_CLIENT_KEY")),
		TikTokClientSecret: strings.TrimSpace(os.Getenv("TIKTOK_CLIENT_SECRET")),
	}, nil
}

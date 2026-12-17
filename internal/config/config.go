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

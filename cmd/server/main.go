package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/config"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/httpapi"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	igpub "github.com/draftkuy/draftkuy/internal/publisher/instagram"
	"github.com/draftkuy/draftkuy/internal/publisher/mock"
	tiktokpub "github.com/draftkuy/draftkuy/internal/publisher/tiktok"
	xpub "github.com/draftkuy/draftkuy/internal/publisher/x"
	"github.com/draftkuy/draftkuy/internal/scheduler"
	"github.com/draftkuy/draftkuy/internal/storage"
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

	var store storage.StorageProvider
	var localStore *storage.LocalProvider
	if cfg.StorageDriver == "s3" {
		s3Store, err := storage.NewS3(ctx, storage.S3Config{
			Endpoint:      cfg.S3Endpoint,
			Bucket:        cfg.S3Bucket,
			Region:        cfg.S3Region,
			AccessKey:     cfg.S3AccessKey,
			SecretKey:     cfg.S3SecretKey,
			PublicBaseURL: cfg.S3PublicBaseURL,
		})
		if err != nil {
			log.Fatalf("s3 storage init error: %v", err)
		}
		store = s3Store
	} else {
		ls, err := storage.NewLocal(cfg.DataDir, cfg.AppURL, cfg.EncryptionKey)
		if err != nil {
			log.Fatalf("local storage init error: %v", err)
		}
		localStore = ls
		store = ls
	}

	spaFS, err := web.DistFS()
	if err != nil {
		log.Fatalf("embedded web dist error: %v", err)
	}

	authSvc := auth.NewService(pool)
	authSvc.SetEncryptionKey(cfg.EncryptionKey)
	mediaSvc := media.NewService(pool, store)
	acctSvc := accounts.NewService(pool)
	acctSvc.SetEncryptionKey(cfg.EncryptionKey)
	postSvc := posts.NewService(pool, mediaSvc)
	postSvc.SetPublisherMode(cfg.PublisherMode)
	notifSvc := notifier.NewService(pool, cfg.EncryptionKey, cfg.AppURL)

	oauthConfigured := map[string]bool{"x": false, "instagram": false, "tiktok": false}
	var adapters map[string]publisher.PublisherAdapter
	if cfg.PublisherMode == "live" {
		adapters = make(map[string]publisher.PublisherAdapter)
		if cfg.XClientID != "" {
			adapters["x"] = xpub.New(xpub.Config{
				ClientID:     cfg.XClientID,
				ClientSecret: cfg.XClientSecret,
				Store:        store,
			})
			oauthConfigured["x"] = true
		}
		if cfg.InstagramAppID != "" {
			adapters["instagram"] = igpub.New(igpub.Config{
				AppID:     cfg.InstagramAppID,
				AppSecret: cfg.InstagramAppSecret,
			})
			oauthConfigured["instagram"] = true
		}
		if cfg.TikTokClientKey != "" {
			adapters["tiktok"] = tiktokpub.New(tiktokpub.Config{
				ClientKey:    cfg.TikTokClientKey,
				ClientSecret: cfg.TikTokClientSecret,
				Store:        store,
			})
			oauthConfigured["tiktok"] = true
		}
	} else {
		adapters = map[string]publisher.PublisherAdapter{
			"x":         mock.New("x"),
			"instagram": mock.New("instagram"),
			"tiktok":    mock.New("tiktok"),
		}
	}
	worker := scheduler.NewWorker(pool, store, mediaSvc, notifSvc, cfg.EncryptionKey, adapters)
	go worker.Start(ctx)

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpapi.NewServer(httpapi.ServerDeps{
			Config:          cfg,
			Pool:            pool,
			AuthSvc:         authSvc,
			LocalStore:      localStore,
			MediaSvc:        mediaSvc,
			AcctSvc:         acctSvc,
			PostSvc:         postSvc,
			NotifSvc:        notifSvc,
			Worker:          worker,
			Adapters:        adapters,
			OAuthConfigured: oauthConfigured,
			SPAFS:           spaFS,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("DraftKuy listening on %s (APP_URL=%s, STORAGE=%s, MODE=%s)", srv.Addr, cfg.AppURL, cfg.StorageDriver, cfg.PublisherMode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

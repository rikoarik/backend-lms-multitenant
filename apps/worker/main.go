package main

import (
	"context"
	"encoding/base64"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityDelivery "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/delivery"
	identityPostgres "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/media/application"
	mediaInfra "github.com/dexotic/dexotic-lms/internal/media/infrastructure/postgres"
	mediaScanner "github.com/dexotic/dexotic-lms/internal/media/infrastructure/scanner"
	mediaStorage "github.com/dexotic/dexotic-lms/internal/media/infrastructure/storage"
	mediaTranscoder "github.com/dexotic/dexotic-lms/internal/media/infrastructure/transcoder"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
)

// Version is the provisional worker version (reversible at G1).
const Version = "v0.0.2-wp03"

func main() {
	// Local-only .env loading; production uses secret store. Missing file is fine.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	pool, err := db.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	cancel()
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	runCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := log.New(os.Stdout, "worker ", log.LstdFlags|log.LUTC)
	logger.Printf("worker ready env=%s version=%s", cfg.Env, Version)

	if cfg.WorkerHealthAddr != "" {
		if err := serveHealth(runCtx, cfg.WorkerHealthAddr, Version, logger); err != nil {
			log.Fatalf("worker health: %v", err)
		}
	}

	storage, err := mediaStorage.NewLocal(cfg.MediaStorageDir, "")
	if err != nil {
		log.Fatalf("media storage: %v", err)
	}
	mediaSvc := application.NewService(
		mediaInfra.NewFactory(), pool, clock.SystemClock{},
		storage, mediaScanner.NewStructural(), mediaTranscoder.NewFFmpeg(),
		nil, // quota is only read by the API use cases
	)

	go runMediaLoop(runCtx, mediaSvc, logger)
	if cfg.IdentityRateLimitKey != "" {
		go runIdentityRateCleanup(runCtx, identityPostgres.PublicRateStore{Tx: pool}, logger)
	}
	if cfg.IdentityDeliveryEndpoint != "" || cfg.IdentityDeliveryAPIKey != "" {
		key, err := base64.StdEncoding.DecodeString(cfg.IdentityDeliveryKey)
		if err != nil {
			log.Fatal("invalid identity delivery key encoding")
		}
		sealer, err := identityDelivery.NewSealer(key)
		if err != nil {
			log.Fatal("invalid identity delivery key")
		}
		provider, err := identityDelivery.NewHTTPProvider(cfg.IdentityDeliveryEndpoint, cfg.IdentityDeliveryAPIKey)
		if err != nil {
			log.Fatal("invalid identity delivery gateway configuration")
		}
		worker := identityApp.DeliveryWorker{Queue: identityPostgres.NewDeliveryQueue(pool), Opener: sealer, Provider: provider, Clock: clock.SystemClock{}, Lease: time.Minute, RetryDelay: time.Minute}
		go runIdentityDeliveryLoop(runCtx, worker, logger)
	}

	relay := outbox.NewRelay(pool, 2*time.Second, logger)
	if err := relay.Run(runCtx); err != nil && err != context.Canceled {
		logger.Printf("relay stopped: %v", err)
	}
	logger.Printf("worker stopped")
}

func runIdentityRateCleanup(ctx context.Context, store identityPostgres.PublicRateStore, logger *log.Logger) {
	delay := time.Duration(0)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		batchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		more, err := identityApp.PrunePublicRateBuckets(batchCtx, store, time.Now().UTC())
		cancel()
		if ctx.Err() != nil {
			return
		}
		delay = identityApp.PublicRateWindow
		if err != nil {
			logger.Print("identity rate bucket cleanup failed")
		} else if more {
			delay = time.Second
		}
		timer.Reset(delay)
	}
}

func runIdentityDeliveryLoop(ctx context.Context, worker identityApp.DeliveryWorker, logger *log.Logger) {
	for {
		worked, err := worker.ProcessNext(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			logger.Print("identity delivery attempt failed")
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// runMediaLoop claims and processes media jobs until the context is cancelled.
// A missing job waits one interval; an error is logged and retried rather than
// terminating the worker.
func runMediaLoop(ctx context.Context, svc *application.Service, logger *log.Logger) {
	const interval = 2 * time.Second
	for {
		worked, err := svc.ProcessNext(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Printf("media job failed: %v", err)
		}
		if worked {
			continue // drain the queue before sleeping
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

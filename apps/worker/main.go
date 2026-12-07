package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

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

	relay := outbox.NewRelay(pool, 2*time.Second, logger)
	if err := relay.Run(runCtx); err != nil && err != context.Canceled {
		logger.Printf("relay stopped: %v", err)
	}
	logger.Printf("worker stopped")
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

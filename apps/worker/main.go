package main

import (
	"context"
	"log"
	"time"

	"github.com/joho/godotenv"

	"github.com/dexotic/dexotic-lms/internal/shared/config"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Version is the provisional worker version (reversible at G1).
const Version = "v0.0.0-wp00"

func main() {
	// Local-only .env loading; production uses secret store. Missing file is fine.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	log.Printf("worker ready env=%s version=%s db=testSet=%v", cfg.Env, Version, cfg.TestDatabaseURL != "")
	select {}
}

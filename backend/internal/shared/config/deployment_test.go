package config

import "testing"

// Production must fail fast when the database URL is absent: the development
// fallback points at a /tmp socket that exists on no deployed host, which would
// otherwise surface as a confusing ping failure instead of a config error.
func TestLoadProductionRequiresDatabaseURL(t *testing.T) {
	t.Setenv("LMS_ENV", "production")
	t.Setenv("LMS_DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted LMS_ENV=production without LMS_DATABASE_URL")
	}
}

func TestLoadProductionUsesConfiguredDatabaseURL(t *testing.T) {
	t.Setenv("LMS_ENV", "production")
	t.Setenv("LMS_DATABASE_URL", "postgres://lms:secret@db.internal:5432/lms?sslmode=require")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres://lms:secret@db.internal:5432/lms?sslmode=require" {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if !cfg.IsProduction() {
		t.Fatal("IsProduction() = false")
	}
}

// Development keeps the local-socket convenience default.
func TestLoadDevelopmentKeepsLocalDefault(t *testing.T) {
	t.Setenv("LMS_ENV", "development")
	t.Setenv("LMS_DATABASE_URL", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres:///dexotic_lms_dev?host=/tmp&sslmode=disable" {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

// Only "production" is strict; other environments keep the local default.
func TestLoadStagingKeepsLocalDefault(t *testing.T) {
	t.Setenv("LMS_ENV", "staging")
	t.Setenv("LMS_DATABASE_URL", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("staging must not require LMS_DATABASE_URL: %v", err)
	}
	if cfg.DatabaseURL != "postgres:///dexotic_lms_dev?host=/tmp&sslmode=disable" {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

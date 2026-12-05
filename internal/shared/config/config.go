package config

import (
	"fmt"
	"os"
	"strings"
)

// Config is typed startup configuration. Missing required values fail fast.
// Secrets come from the environment/secret store only; never commit them.
type Config struct {
	Env                    string
	APIAddr                string
	DatabaseURL            string
	TestDatabaseURL        string
	LogLevel               string
	ProvisioningPolicyJSON string
}

// Load reads and validates configuration. Local .env loading is done by the
// caller (apps/api, apps/worker) via godotenv when present; this package never
// imports provider SDKs or touches the network.
func Load() (Config, error) {
	cfg := Config{
		Env:                    envOr("LMS_ENV", "development"),
		APIAddr:                envOr("LMS_API_ADDR", ":8080"),
		DatabaseURL:            strings.TrimSpace(os.Getenv("LMS_DATABASE_URL")),
		TestDatabaseURL:        strings.TrimSpace(os.Getenv("LMS_TEST_DATABASE_URL")),
		LogLevel:               envOr("LMS_LOG_LEVEL", "info"),
		ProvisioningPolicyJSON: strings.TrimSpace(os.Getenv("LMS_PROVISIONING_POLICY_JSON")),
	}
	if cfg.DatabaseURL == "" {
		// Local provisional default over the Postgres.app unix socket.
		// Production must supply LMS_DATABASE_URL via secret store.
		cfg.DatabaseURL = "postgres:///dexotic_lms_dev?host=/tmp&sslmode=disable"
	}
	if cfg.TestDatabaseURL == "" {
		cfg.TestDatabaseURL = "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	}
	if cfg.APIAddr == "" {
		return Config{}, fmt.Errorf("LMS_API_ADDR must not be empty")
	}
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("LMS_LOG_LEVEL must be debug|info|warn|error, got %q", cfg.LogLevel)
	}
	return cfg, nil
}

// Redacted returns cfg without secret material for logs/evidence.
func (c Config) Redacted() map[string]string {
	return map[string]string{
		"env":      c.Env,
		"apiAddr":  c.APIAddr,
		"logLevel": c.LogLevel,
		"dbSet":    boolStr(c.DatabaseURL != ""),
		"testSet":  boolStr(c.TestDatabaseURL != ""),
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

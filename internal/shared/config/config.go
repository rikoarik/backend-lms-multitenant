package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config is typed startup configuration. Missing required values fail fast.
// Secrets come from the environment/secret store only; never commit them.
type Config struct {
	Env             string
	APIAddr         string
	DatabaseURL     string
	TestDatabaseURL string
	LogLevel        string
	// CORSOrigins is a comma-separated browser origin allowlist for local
	// development. Empty means same-origin only.
	CORSOrigins string
	// PlatformAdminEmails is the provisional platform-operator allowlist used
	// until the G1 platform role model is approved (ADR-004). Empty means no
	// actor has platform access.
	PlatformAdminEmails []string
	// MediaStorageDir is the provisional local object-store root for WP03
	// uploads and derived variants (ADR-005). A remote object store replaces
	// this adapter at G1.
	MediaStorageDir string
	// DBMaxConns caps the PostgreSQL connection pool per process. It defaults
	// to the historical value of 10 so behaviour only changes when an operator
	// sets LMS_DB_MAX_CONNS deliberately. Size it against NFR-04: each read
	// request uses several short transactions, so the ceiling binds hard.
	DBMaxConns int
	// Separate base64-encoded keys protect rate subjects and queued messages.
	IdentityRateLimitKey     string
	IdentityDeliveryKey      string
	IdentityDeliveryEndpoint string
	IdentityDeliveryAPIKey   string
	// WorkerHealthAddr is the daemon liveness listener for apps/worker, e.g.
	// ":8090" on Vercel Daemons. Empty disables it for local runs and tests.
	WorkerHealthAddr string
	// SchoolAttendanceBackfillDays is how many civil days before today may
	// receive a new attendance entry (decision S2). Defaults to 7.
	SchoolAttendanceBackfillDays int
	// SchoolAttendanceCorrectionDays bounds a delegated teacher's correction
	// window (decision S3). Defaults to 7.
	SchoolAttendanceCorrectionDays int
}

// Load reads and validates configuration. Local .env loading is done by the
// caller (apps/api, apps/worker) via godotenv when present; this package never
// imports provider SDKs or touches the network.
//
// PORT (Vercel/container runtimes): when LMS_API_ADDR still holds the default
// value, a PORT env var overrides just the port — e.g. PORT=80 with the
// default :8080 yields :80. An explicit LMS_API_ADDR always wins.
func Load() (Config, error) {
	addr := envOr("LMS_API_ADDR", ":8080")
	const defaultAddr = ":8080"
	if addr == defaultAddr {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			if strings.HasPrefix(port, ":") {
				addr = port
			} else {
				addr = ":" + strings.TrimLeft(port, ":")
			}
		}
	}
	cfg := Config{
		Env:                 envOr("LMS_ENV", "development"),
		APIAddr:             addr,
		DatabaseURL:         strings.TrimSpace(os.Getenv("LMS_DATABASE_URL")),
		TestDatabaseURL:     strings.TrimSpace(os.Getenv("LMS_TEST_DATABASE_URL")),
		LogLevel:            envOr("LMS_LOG_LEVEL", "info"),
		CORSOrigins:         strings.TrimSpace(os.Getenv("LMS_CORS_ORIGINS")),
		PlatformAdminEmails: splitCSV(os.Getenv("LMS_PLATFORM_ADMIN_EMAILS")),
		// Provisional local media root (ADR-005). Production must point this at
		// a persistent volume when no object-store adapter is approved yet.
		MediaStorageDir:          envOr("LMS_MEDIA_STORAGE_DIR", "./.data/media"),
		DBMaxConns:               envInt("LMS_DB_MAX_CONNS", defaultDBMaxConns),
		IdentityRateLimitKey:     strings.TrimSpace(os.Getenv("LMS_IDENTITY_RATE_LIMIT_KEY")),
		IdentityDeliveryKey:      strings.TrimSpace(os.Getenv("LMS_IDENTITY_DELIVERY_KEY")),
		IdentityDeliveryEndpoint: strings.TrimSpace(os.Getenv("LMS_IDENTITY_DELIVERY_ENDPOINT")),
		IdentityDeliveryAPIKey:   strings.TrimSpace(os.Getenv("LMS_IDENTITY_DELIVERY_API_KEY")),
		WorkerHealthAddr:         strings.TrimSpace(os.Getenv("LMS_WORKER_HEALTH_ADDR")),
	}
	cfg.SchoolAttendanceBackfillDays = envInt("LMS_SCHOOL_ATTENDANCE_BACKFILL_DAYS", 7)
	cfg.SchoolAttendanceCorrectionDays = envInt("LMS_SCHOOL_ATTENDANCE_CORRECTION_DAYS", 7)
	if cfg.SchoolAttendanceBackfillDays < 0 || cfg.SchoolAttendanceBackfillDays > 366 {
		return Config{}, fmt.Errorf("LMS_SCHOOL_ATTENDANCE_BACKFILL_DAYS must be between 0 and 366")
	}
	if cfg.SchoolAttendanceCorrectionDays < 0 || cfg.SchoolAttendanceCorrectionDays > 366 {
		return Config{}, fmt.Errorf("LMS_SCHOOL_ATTENDANCE_CORRECTION_DAYS must be between 0 and 366")
	}
	if cfg.DBMaxConns < 1 || cfg.DBMaxConns > maxDBMaxConns {
		return Config{}, fmt.Errorf("LMS_DB_MAX_CONNS must be between 1 and %d, got %d", maxDBMaxConns, cfg.DBMaxConns)
	}
	if cfg.DatabaseURL == "" {
		// The local socket default is a development convenience only. A
		// production process that silently fell back to it would try to reach a
		// socket that exists on no deployed host, and the failure would surface
		// as a confusing ping error after a 5s timeout. Fail at startup instead
		// (AGENTS.md §4: missing required config fails safely).
		if cfg.IsProduction() {
			return Config{}, fmt.Errorf("LMS_DATABASE_URL must be set when LMS_ENV=production")
		}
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
	if cfg.Env == "" {
		cfg.Env = "development"
	}
	return cfg, nil
}

// IsProduction reports whether the process runs in a production environment.
func (c Config) IsProduction() bool {
	return strings.EqualFold(c.Env, "production")
}

// PlatformPolicyEmails returns the allowlist that may authorize platform
// console routes. Production denies every password-only session outright
// (WP16), so the list is empty there regardless of configuration. Keeping the
// decision here makes the fail-closed rule testable instead of living only in
// apps/api/main.go.
func (c Config) PlatformPolicyEmails() []string {
	if c.IsProduction() {
		return nil
	}
	return c.PlatformAdminEmails
}

// IsPlatformAdmin reports whether email is in the provisional platform
// operator allowlist. Comparison is case-insensitive and the list is never
// exposed to clients. Production platform access is decided by
// PlatformPolicyEmails, not by this helper.
func (c Config) IsPlatformAdmin(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return false
	}
	for _, candidate := range c.PlatformAdminEmails {
		if candidate == email {
			return true
		}
	}
	return false
}

// Redacted returns cfg without secret material for logs/evidence.
func (c Config) Redacted() map[string]string {
	return map[string]string{
		"env":              c.Env,
		"apiAddr":          c.APIAddr,
		"logLevel":         c.LogLevel,
		"dbSet":            boolStr(c.DatabaseURL != ""),
		"testSet":          boolStr(c.TestDatabaseURL != ""),
		"workerHealthAddr": c.WorkerHealthAddr,
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// defaultDBMaxConns preserves the pre-existing pool size. Raising it is an
// operator decision backed by a load measurement, never a silent default.
const (
	defaultDBMaxConns = 10
	maxDBMaxConns     = 100
)

// envInt parses a positive integer override, falling back on empty or invalid
// input. Invalid values are reported by the caller's range check, not silently
// coerced into a pool size.
func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

// splitCSV normalizes a comma-separated allowlist. Empty entries are dropped
// and values are lower-cased so duplicate casing cannot widen the list.
func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		value := strings.ToLower(strings.TrimSpace(part))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

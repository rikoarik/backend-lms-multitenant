package config

import "testing"

func TestEmailWorkerConfigurationFailsClosed(t *testing.T) {
	t.Setenv("LMS_EMAIL_WORKER_ENABLED", "")
	if cfg, err := LoadEmailWorker(); err != nil || cfg.Enabled {
		t.Fatal("worker should default disabled")
	}
	t.Setenv("LMS_EMAIL_WORKER_ENABLED", "true")
	for _, name := range []string{"LMS_EMAIL_QUEUE_DATABASE_URL", "LMS_EMAIL_ISSUER_DATABASE_URL", "LMS_EMAIL_QUEUE_ACTIVE_KEY_ID", "LMS_EMAIL_QUEUE_KEYS_JSON", "LMS_EMAIL_SMTP_ADDRESS", "LMS_EMAIL_SMTP_FROM", "LMS_EMAIL_SMTP_TLS_MODE", "LMS_EMAIL_SMTP_SUBJECT", "LMS_EMAIL_SMTP_PREAMBLE", "LMS_EMAIL_SMTP_TIMEOUT", "LMS_EMAIL_CHALLENGE_TTL", "LMS_EMAIL_WORKER_LEASE", "LMS_EMAIL_WORKER_RETRY_DELAY", "LMS_EMAIL_WORKER_POLL_INTERVAL", "LMS_EMAIL_WORKER_MAX_ATTEMPTS"} {
		t.Setenv(name, "")
	}
	t.Setenv("LMS_EMAIL_SMTP_USERNAME", "")
	t.Setenv("LMS_EMAIL_SMTP_PASSWORD", "")
	if _, err := LoadEmailWorker(); err == nil {
		t.Fatal("incomplete configuration accepted")
	}
	for k, v := range map[string]string{"LMS_EMAIL_QUEUE_DATABASE_URL": "postgres://queue@localhost/test", "LMS_EMAIL_ISSUER_DATABASE_URL": "postgres://issuer@localhost/test", "LMS_EMAIL_QUEUE_ACTIVE_KEY_ID": "k1", "LMS_EMAIL_QUEUE_KEYS_JSON": "{}", "LMS_EMAIL_SMTP_ADDRESS": "localhost:465", "LMS_EMAIL_SMTP_FROM": "sender@example.test", "LMS_EMAIL_SMTP_TLS_MODE": "implicit", "LMS_EMAIL_SMTP_SUBJECT": "Verify", "LMS_EMAIL_SMTP_PREAMBLE": "Code", "LMS_EMAIL_SMTP_TIMEOUT": "5s", "LMS_EMAIL_CHALLENGE_TTL": "5m", "LMS_EMAIL_WORKER_LEASE": "30s", "LMS_EMAIL_WORKER_RETRY_DELAY": "2s", "LMS_EMAIL_WORKER_POLL_INTERVAL": "1s", "LMS_EMAIL_WORKER_MAX_ATTEMPTS": "3"} {
		t.Setenv(k, v)
	}
	if cfg, err := LoadEmailWorker(); err != nil || !cfg.Enabled {
		t.Fatalf("complete configuration rejected: %v", err)
	}
	t.Setenv("LMS_EMAIL_WORKER_LEASE", "5s")
	if _, err := LoadEmailWorker(); err == nil {
		t.Fatal("lease not longer than SMTP timeout")
	}
	t.Setenv("LMS_EMAIL_WORKER_LEASE", "30s")
	t.Setenv("LMS_EMAIL_SMTP_PASSWORD", "secret")
	if _, err := LoadEmailWorker(); err == nil {
		t.Fatal("password without username accepted")
	}
}

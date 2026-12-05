package config

import "testing"

func TestDatabaseConfigurationRequiresExplicitURL(t *testing.T) {
	t.Setenv("LMS_DATABASE_URL", "  ")
	t.Setenv("LMS_TEST_DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing database URL accepted")
	}
	t.Setenv("LMS_DATABASE_URL", " postgres://example.invalid/db ")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres://example.invalid/db" || cfg.TestDatabaseURL != "" {
		t.Fatal("database configuration did not preserve explicit values")
	}
}

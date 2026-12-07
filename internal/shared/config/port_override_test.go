package config

import (
	"os"
	"testing"
)

func TestPortOverridesDefaultAddr(t *testing.T) {
	os.Setenv("PORT", "80")
	os.Unsetenv("LMS_API_ADDR")
	defer os.Unsetenv("PORT")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIAddr != ":80" {
		t.Fatalf("APIAddr = %q, want :80", cfg.APIAddr)
	}
}

func TestExplicitAddrWinsOverPort(t *testing.T) {
	os.Setenv("PORT", "80")
	os.Setenv("LMS_API_ADDR", ":9000")
	defer os.Unsetenv("PORT")
	defer os.Unsetenv("LMS_API_ADDR")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIAddr != ":9000" {
		t.Fatalf("APIAddr = %q, want :9000", cfg.APIAddr)
	}
}

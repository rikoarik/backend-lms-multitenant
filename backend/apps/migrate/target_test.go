package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRefusesUnverifiedTarget(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const db = "dexotic_be00_test"
	for _, tc := range []struct{ root, db string }{
		{"localhost", db},
		{root, "dexotic_lms_dev"},
		{root, db},
	} {
		_, cleanup, err := openTarget(context.Background(), tc.root, tc.db)
		if err == nil {
			cleanup()
			t.Fatalf("accepted unverified target %s/%s", tc.root, tc.db)
		}
	}
}

func TestRefusesAmbientPGConnectionSettings(t *testing.T) {
	t.Setenv("PGSERVICE", "arbitrary")
	if _, err := (target{}).connect(); err == nil {
		t.Fatal("accepted ambient PostgreSQL settings")
	}
}

func TestMarkerBindsDatabaseOID(t *testing.T) {
	const id = "1234567890123456789"
	const name = "dexotic_be00_test"
	const line = name + " 12345\n"
	gotID, gotOID, err := parseMarker(id+"\n"+line, name)
	if err != nil || gotID != id || gotOID != "12345" {
		t.Fatalf("expected bound system ID and database OID, got %q %q: %v", gotID, gotOID, err)
	}
	for _, raw := range []string{
		id + "\n", id + "\ndexotic_be00_other 12345\n", id + "\n" + line + line,
		id + "\n" + line + "dexotic_be00_other 12345\n",
	} {
		if _, _, err := parseMarker(raw, name); err == nil {
			t.Fatalf("accepted missing or duplicate database identity: %q", raw)
		}
	}
}

func TestMarkerLockWaitIsCancelable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker")
	first, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := lockMarker(context.Background(), int(first.Fd())); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := lockMarker(ctx, int(second.Fd())); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("competing migration should wait and respect cancellation, got %v", err)
	}
}

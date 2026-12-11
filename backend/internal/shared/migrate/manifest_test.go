package migrate

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dexotic/dexotic-lms/backend/db/migrations"
	"github.com/jackc/pgx/v5"
)

func TestLoad(t *testing.T) {
	fsys := fstest.MapFS{"002_second.sql": {Data: []byte("SELECT 2;")}, "001_first.sql": {Data: []byte("BEGIN; SELECT 1; COMMIT;")}}
	got, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Version != 1 || got[0].Hash != sha256.Sum256(fsys["001_first.sql"].Data) {
		t.Fatalf("unexpected manifest: %#v", got)
	}
	fsys["0001_duplicate.sql"] = &fstest.MapFile{Data: []byte("SELECT 3;")}
	if _, err = Load(fsys); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestLoadRejectsInvalidInventory(t *testing.T) {
	tests := []struct {
		name  string
		files fstest.MapFS
	}{
		{"empty", fstest.MapFS{}},
		{"invalid filename", fstest.MapFS{"migration.sql": {Data: []byte("SELECT 1;")}}},
		{"zero version", fstest.MapFS{"000000_zero.sql": {Data: []byte("SELECT 1;")}}},
		{"nested directory", fstest.MapFS{"nested/000001_test.sql": {Data: []byte("SELECT 1;")}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Load(tt.files); err == nil {
				t.Fatal("expected invalid inventory to be rejected")
			}
		})
	}
}

func TestLoadHashesOriginalSQLBytes(t *testing.T) {
	original := []byte("BEGIN;\nSELECT 1;\nCOMMIT;")
	manifest, err := Load(fstest.MapFS{"000001_wrapped.sql": {Data: original}})
	if err != nil {
		t.Fatal(err)
	}
	if got := manifest[0].Hash; got != sha256.Sum256(original) {
		t.Fatalf("manifest hash = %x, want hash of original SQL bytes %x", got, sha256.Sum256(original))
	}
	if manifest[0].SQL != string(original) {
		t.Fatal("manifest did not preserve original SQL bytes")
	}
	unwrapped, err := unwrap(manifest[0].SQL)
	if err != nil {
		t.Fatal(err)
	}
	if unwrapped == manifest[0].SQL {
		t.Fatal("test fixture must demonstrate a distinct execution representation")
	}
}

func TestRunRejectsAlteredMigrationBeforeDatabaseUse(t *testing.T) {
	migrations, err := Load(fstest.MapFS{"000001_test.sql": {Data: []byte("SELECT 1;")}})
	if err != nil {
		t.Fatal(err)
	}
	migrations[0].SQL = "SELECT 2;"
	// An uninitialized connection must never be reached when preflight rejects the manifest.
	err = Run(context.Background(), &pgx.Conn{}, migrations, "test")
	if err == nil || !strings.Contains(err.Error(), "invalid or unordered migration manifest") {
		t.Fatalf("expected tampered manifest rejection, got %v", err)
	}
}

func TestRunRejectsMismatchedVersionAndFilename(t *testing.T) {
	migrations, err := Load(fstest.MapFS{"000001_test.sql": {Data: []byte("SELECT 1;")}})
	if err != nil {
		t.Fatal(err)
	}
	migrations[0].Version = 2
	err = Run(context.Background(), &pgx.Conn{}, migrations, "test")
	if err == nil || !strings.Contains(err.Error(), "invalid or unordered migration manifest") {
		t.Fatalf("expected identity mismatch rejection, got %v", err)
	}
}

func TestEmbeddedManifestRejectsDuplicateVersions(t *testing.T) {
	_, err := Load(migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "duplicate migration version 20") {
		t.Fatalf("expected duplicate version 20, got %v", err)
	}
}

func TestEmbeddedManifestRejectsVersion21Collision(t *testing.T) {
	files := fstest.MapFS{}
	for _, name := range []string{"000021_assisted_onboarding.sql", "000021_attempt_answer_order.sql"} {
		data, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	_, err := Load(files)
	if err == nil || !strings.Contains(err.Error(), "duplicate migration version 21") {
		t.Fatalf("expected duplicate version 21, got %v", err)
	}
}

func TestUnwrap(t *testing.T) {
	tests := []struct {
		sql  string
		fail bool
		want string
	}{
		{"-- before\nBEGIN; SELECT 'COMMIT;'; /* nested /* ; */ ok */ COMMIT; -- after", false, "SELECT 'COMMIT;'"},
		{"BEGIN; DO $x$ BEGIN ROLLBACK; END $x$; COMMIT;", true, ""},
		{"SELECT pg_catalog.\"set_config\"('standard_conforming_strings', 'off', true);", true, ""},
		{"SELECT E'hello\\' ; COMMIT';", false, "SELECT E'hello"},
		{"BEGIN; SELECT 1; COMMIT AND CHAIN;", true, ""},
		{"SELECT 1; ROLLBACK;", true, ""},
		{"BEGIN; SAVEPOINT x; COMMIT;", true, ""},
		{"START TRANSACTION; SELECT 1;", true, ""},
		{"SELECT $x$unterminated;", true, ""},
		{"SELECT $_tag$procedural body$_tag$;", true, ""},
		{"SELECT 1; /* unterminated", true, ""},
		{"BEGIN; COMMIT;", true, ""},
		{"SET standard_conforming_strings=off; SELECT 1;", true, ""},
		{"RESET ALL;", true, ""},
		{"SELECT set_config('standard_conforming_strings', 'off', true);", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.sql, func(t *testing.T) {
			got, err := unwrap(tt.sql)
			if (err != nil) != tt.fail {
				t.Fatalf("error %v", err)
			}
			if !tt.fail && !strings.Contains(got, tt.want) {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestUnwrapPreservesExactOutputBytesAndHash(t *testing.T) {
	tests := []struct {
		name       string
		original   string
		want       string
		wantSHA256 string
	}{
		{
			name:       "plain wrapper",
			original:   "BEGIN;\nSELECT 1;\nCOMMIT;",
			want:       "\nSELECT 1;\n",
			wantSHA256: "91c7e6debe110f458113b6875bae8f4c01ca634dd2781521e18b25ab846c5b65",
		},
		{
			name:       "line and nested block comments",
			original:   "-- prefix\nBEGIN; /* keep */\nSELECT 2; -- middle\nCOMMIT; /* suffix */",
			want:       "-- prefix\n /* keep */\nSELECT 2; -- middle\n /* suffix */",
			wantSHA256: "7ee3b2cdd8ddb4cfe2bc61644b51fcd5c4b0cd62a4e4822e84018f0b2b1d2e47",
		},
		{
			name:       "escaped and doubled quote literals",
			original:   "BEGIN;\nSELECT E'it\\'s; still data', 'it''s; data';\nCOMMIT;",
			want:       "\nSELECT E'it\\'s; still data', 'it''s; data';\n",
			wantSHA256: "f77367ddef7a465809bd91f0c665a395f5673ba4c3e16add4719eacc371bdb7f",
		},
		{
			name:       "boundary whitespace",
			original:   "  BEGIN;  SELECT 3;  COMMIT;  ",
			want:       "    SELECT 3;    ",
			wantSHA256: "f66ec119ba8a4392fd2345fb2ccd7803a43837fb64e1124778d1b86c9602a94f",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := unwrap(tt.original)
			if err != nil {
				t.Fatalf("unwrap() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("unwrap() bytes mismatch:\\n got: %q\\nwant: %q", got, tt.want)
			}
			if gotHash := fmt.Sprintf("%x", sha256.Sum256([]byte(got))); gotHash != tt.wantSHA256 {
				t.Fatalf("unwrap() SHA-256 = %s, want %s", gotHash, tt.wantSHA256)
			}
		})
	}
}

func TestUnwrapRejectsInvalidSyntax(t *testing.T) {
	tests := []struct {
		name string
		sql  string
	}{
		{"unterminated single quote", "BEGIN; SELECT 'unfinished; COMMIT;"},
		{"unterminated escape string", "BEGIN; SELECT E'unfinished\\\\; COMMIT;"},
		{"unterminated dollar quote", "BEGIN; SELECT $tag$unfinished; COMMIT;"},
		{"unterminated nested comment", "BEGIN; SELECT 1; /* outer /* inner */ COMMIT;"},
		{"quoted identifier", "BEGIN; SELECT \\\"name\\\"; COMMIT;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := unwrap(tt.sql); err == nil {
				t.Fatalf("unwrap() = %q, want syntax rejection", got)
			}
		})
	}
}

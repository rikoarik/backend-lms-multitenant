package canonical

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOriginalDevelopmentBaseline(t *testing.T) {
	entries, sqlFiles, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	const count = 30
	const snapshot = "9c4d3c94f717525d6a0ebe07ee0808baff3c7d8cf0c31a4907cbfc2e33069ef6"
	if len(entries) < count {
		t.Fatal("original baseline must not lose migrations")
	}
	originals, err := filepath.Glob("../migrations/*.sql")
	if err != nil || len(originals) != count {
		t.Fatalf("expected %d historical sources, found %d: %v", count, len(originals), err)
	}
	var reviewed strings.Builder
	for i, m := range entries[:count] {
		fmt.Fprintf(&reviewed, "%d|%s|%s|%s|%s\n", m.Version, m.Name, m.SHA256, m.Source, m.SourceSHA256)
		if filepath.Base(originals[i]) != m.Source {
			t.Fatalf("unexpected source order at version %d", m.Version)
		}
		raw, err := os.ReadFile(originals[i])
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != m.SourceSHA256 {
			t.Fatalf("historical source changed: %s (%v)", m.Source, err)
		}
		sql, err := fs.ReadFile(sqlFiles, m.Name)
		if err != nil {
			t.Fatal(err)
		}
		want := migrationEnvelope + removeKnownWrappers(string(raw)) + migrationEnd
		if string(sql) != want {
			t.Fatalf("canonical SQL unexpectedly differs from its historical source: %s", m.Name)
		}
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(reviewed.String()))) != snapshot {
		t.Fatal("an entry in the reviewed baseline changed; append a new migration instead")
	}
}

func removeKnownWrappers(sql string) string {
	var body strings.Builder
	for line := range strings.SplitAfterSeq(sql, "\n") {
		if line != "BEGIN;\n" && line != "COMMIT;\n" {
			body.WriteString(line)
		}
	}
	return body.String()
}

func TestRejectsInvalidBundle(t *testing.T) {
	const name = "000001_example.sql"
	const body = migrationEnvelope + "SELECT 1;\n" + migrationEnd
	manifest := func(version int, text string) []byte {
		return fmt.Appendf(nil, `[{"version":%d,"name":%q,"sha256":"%x"}]`,
			version, name, sha256.Sum256([]byte(text)))
	}
	for _, tc := range []struct {
		name     string
		manifest []byte
		body     string
	}{
		{"changed SQL", manifest(1, body), strings.Replace(body, "SELECT 1", "SELECT 2", 1)},
		{"out of order", manifest(2, body), body},
		{"no transaction annotation", manifest(1, body+"-- +goose NO TRANSACTION\n"),
			body + "-- +goose NO TRANSACTION\n"},
		{"env substitution", manifest(1, migrationEnvelope+"-- +goose ENVSUB ON\nSELECT 1;\n"+migrationEnd),
			migrationEnvelope + "-- +goose ENVSUB ON\nSELECT 1;\n" + migrationEnd},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{
				"manifest.json": {Data: tc.manifest},
				"sql/" + name:   {Data: []byte(tc.body)},
			}
			if _, _, err := load(files); err == nil {
				t.Fatal("invalid bundle accepted")
			}
		})
	}
}

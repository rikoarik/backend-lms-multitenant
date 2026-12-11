// Package canonical embeds the forward-only disposable development lineage.
package canonical

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

//go:embed manifest.json sql/*.sql
var bundle embed.FS

const migrationEnvelope = "-- +goose Up\n-- +goose StatementBegin\n"
const migrationEnd = "-- +goose StatementEnd\n"

var historicalName = regexp.MustCompile(`^[0-9]{6}_[a-z0-9_]+\.sql$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Entry struct {
	Version      int64  `json:"version"`
	Name         string `json:"name"`
	SHA256       string `json:"sha256"`
	Source       string `json:"source,omitempty"`
	SourceSHA256 string `json:"sourceSha256,omitempty"`
}

func Load() ([]Entry, fs.FS, error) {
	return load(bundle)
}

func load(files fs.FS) ([]Entry, fs.FS, error) {
	raw, err := fs.ReadFile(files, "manifest.json")
	if err != nil {
		return nil, nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) == 0 {
		return nil, nil, fmt.Errorf("invalid canonical migration manifest")
	}
	sqlFiles, err := fs.Sub(files, "sql")
	if err != nil {
		return nil, nil, err
	}
	dir, err := fs.ReadDir(sqlFiles, ".")
	if err != nil || len(dir) != len(entries) {
		return nil, nil, fmt.Errorf("canonical migration manifest does not match embedded files")
	}
	sources := make(map[string]bool)
	for i, m := range entries {
		if m.Version != int64(i+1) || m.Name != dir[i].Name() || !historicalName.MatchString(m.Name) ||
			!strings.HasPrefix(m.Name, fmt.Sprintf("%06d_", m.Version)) || !digest.MatchString(m.SHA256) {
			return nil, nil, fmt.Errorf("invalid canonical migration identity at manifest entry %d", i+1)
		}
		if m.Source != "" {
			if !historicalName.MatchString(m.Source) || !digest.MatchString(m.SourceSHA256) || sources[m.Source] {
				return nil, nil, fmt.Errorf("invalid historical provenance for %s", m.Name)
			}
			sources[m.Source] = true
		} else if m.SourceSHA256 != "" {
			return nil, nil, fmt.Errorf("historical digest without a source for %s", m.Name)
		}
		sql, err := fs.ReadFile(sqlFiles, m.Name)
		if err != nil {
			return nil, nil, err
		}
		sum := sha256.Sum256(sql)
		if hex.EncodeToString(sum[:]) != m.SHA256 || !validEnvelope(string(sql)) {
			return nil, nil, fmt.Errorf("canonical hash or SQL envelope mismatch for %s", m.Name)
		}
	}
	return entries, sqlFiles, nil
}

func validEnvelope(sql string) bool {
	body, ok := strings.CutPrefix(sql, migrationEnvelope)
	if !ok {
		return false
	}
	body, ok = strings.CutSuffix(body, migrationEnd)
	if !ok || strings.TrimSpace(body) == "" {
		return false
	}
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") && strings.Contains(line, "+goose") {
			return false
		}
	}
	return true
}

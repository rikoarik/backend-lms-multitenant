package migrate

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
)

type Migration struct {
	Version int64
	Name    string
	Hash    [32]byte
	SQL     string
}

var fileName = regexp.MustCompile(`^([0-9]+)_[a-zA-Z0-9_]+\.sql$`)

// Load validates the entire manifest before any database connection is made.
func Load(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var result []Migration
	versions := map[int64]string{}
	for _, e := range entries {
		if e.IsDir() {
			return nil, fmt.Errorf("unexpected migration directory %q", e.Name())
		}
		if e.Name() == "embed.go" {
			continue
		}
		match := fileName.FindStringSubmatch(e.Name())
		if match == nil {
			return nil, fmt.Errorf("invalid migration filename %q", e.Name())
		}
		v, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("invalid version in %q", e.Name())
		}
		if prev, ok := versions[v]; ok {
			return nil, fmt.Errorf("duplicate migration version %d: %s and %s", v, prev, e.Name())
		}
		versions[v] = e.Name()
	}
	for _, e := range entries {
		if e.Name() == "embed.go" {
			continue
		}
		match := fileName.FindStringSubmatch(e.Name())
		v, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid version in %q", e.Name())
		}
		raw, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		if _, err := unwrap(string(raw)); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		result = append(result, Migration{v, e.Name(), sha256.Sum256(raw), string(raw)})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("empty migration manifest")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Version < result[j].Version })
	return result, nil
}

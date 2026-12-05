// Package postgres creates isolated databases for integration tests only.
package postgres

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IsolatedDatabase requires a dedicated test server and CREATEDB privileges.
// The caller must close its own pools before test cleanup drops the database.
func IsolatedDatabase(t *testing.T) string {
	return IsolatedDatabaseThrough(t, 0)
}

// IsolatedDatabaseThrough applies migrations up to maxVersion; zero means all.
func IsolatedDatabaseThrough(t *testing.T, maxVersion int) string {
	t.Helper()
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := "lms_isolated_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	identifier := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		pool.Close()
		t.Fatal("migration location unavailable")
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(file), "../../..", "db/migrations/*.sql"))
	if err != nil || len(files) == 0 {
		pool.Close()
		t.Fatal("migrations unavailable")
	}
	for _, file := range files {
		prefix := strings.SplitN(filepath.Base(file), "_", 2)[0]
		version, err := strconv.Atoi(prefix)
		if err != nil {
			pool.Close()
			t.Fatal(err)
		}
		if maxVersion > 0 && version > maxVersion {
			continue
		}
		contents, err := os.ReadFile(file)
		if err != nil {
			pool.Close()
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(contents)); err != nil {
			pool.Close()
			t.Fatalf("migration %s failed: %v", filepath.Base(file), err)
		}
	}
	pool.Close()
	return u.String()
}

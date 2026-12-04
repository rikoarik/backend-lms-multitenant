//go:build integration

package db

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWithTenantTransactionScope(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required for integration tests")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	raw, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	pool := &Pool{inner: raw}

	if err := pool.WithTenant(ctx, uuid.Nil, func(pgx.Tx) error {
		t.Fatal("callback called with empty tenant")
		return nil
	}); err == nil {
		t.Fatal("empty tenant must fail")
	}

	rollback := errors.New("rollback")
	for _, expected := range []error{nil, rollback} {
		tenant := uuid.New()
		err := pool.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
			var actual string
			if err := tx.QueryRow(ctx, "SELECT current_setting('app.tenant_id')").Scan(&actual); err != nil {
				return err
			}
			if actual != tenant.String() {
				t.Fatalf("tenant scope = %q, want %q", actual, tenant)
			}
			return expected
		})
		if !errors.Is(err, expected) {
			t.Fatalf("transaction error = %v, want %v", err, expected)
		}
		var remaining *string
		if err := raw.QueryRow(ctx, "SELECT NULLIF(current_setting('app.tenant_id', true), '')").Scan(&remaining); err != nil {
			t.Fatal(err)
		}
		if remaining != nil {
			t.Fatalf("tenant scope leaked after transaction: %s", *remaining)
		}
	}
}

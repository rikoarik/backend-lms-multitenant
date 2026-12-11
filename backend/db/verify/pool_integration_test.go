//go:build integration

package verify

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

const probeRole = "dexotic_be00_probe"

var databaseName = regexp.MustCompile(`^dexotic_be00_[a-z0-9_]+$`)

func probeDSN(t *testing.T) string {
	t.Helper()
	root := os.Getenv("BE00_VERIFY_ROOT")
	database := os.Getenv("BE00_VERIFY_DATABASE")
	if root == "" || !databaseName.MatchString(database) {
		t.Fatal("run this integration test through backend/db/verify/be00.sh")
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil || canonical != root || !filepath.IsAbs(root) {
		t.Fatal("expected an absolute, resolved private cluster root")
	}
	for _, name := range []string{root, filepath.Join(root, "data"), filepath.Join(root, "socket")} {
		info, err := os.Lstat(name)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("expected a private cluster directory: %s", name)
		}
	}
	marker, err := os.Lstat(filepath.Join(root, ".dexotic-be00"))
	if err != nil || !marker.Mode().IsRegular() || marker.Mode().Perm() != 0o600 {
		t.Fatal("expected a private BE00 marker")
	}
	socket := filepath.Join(root, "socket", ".s.PGSQL.5432")
	info, err := os.Lstat(socket)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Fatal("expected a live Unix socket in the private cluster")
	}
	params := url.Values{"user": {probeRole}, "host": {filepath.Dir(socket)}, "port": {"5432"},
		"sslmode": {"disable"}, "connect_timeout": {"5"}}
	dsn := url.URL{Scheme: "postgresql", Path: "/" + database, RawQuery: params.Encode()}
	return dsn.String()
}

func checkScopedRows(exec db.Executor, ctx context.Context, want [][]string, backendPID *int) error {
	var user, login string
	var pid int
	var active, unixSocket bool
	err := exec.QueryRow(ctx, `SELECT current_user, session_user, pg_backend_pid(),
		row_security_active('public.courses'::regclass) AND row_security_active('public.payments'::regclass),
		inet_server_addr() IS NULL`).Scan(&user, &login, &pid, &active, &unixSocket)
	if err != nil {
		return err
	}
	if user != "dexotic_app" || login != probeRole || !active || !unixSocket {
		return fmt.Errorf("unexpected connection: role=%s login=%s RLS=%t Unix socket=%t",
			user, login, active, unixSocket)
	}
	if *backendPID != 0 && pid != *backendPID {
		return fmt.Errorf("physical session changed from %d to %d", *backendPID, pid)
	}
	*backendPID = pid

	queries := []string{
		`SELECT title FROM public.courses ORDER BY title`,
		`SELECT p.amount_minor::text || ':' || p.currency FROM public.payments p
		 JOIN public.orders o ON o.id = p.order_id AND o.tenant_id = p.tenant_id ORDER BY p.amount_minor`,
		`SELECT score_percent::text FROM public.academic_released_results ORDER BY score_percent`,
		`SELECT case_ref FROM public.onboarding_cases ORDER BY case_ref`,
	}
	for i, query := range queries {
		var got []string
		rows, err := exec.Query(ctx, query)
		if err != nil {
			return err
		}
		for rows.Next() {
			var item string
			if err := rows.Scan(&item); err != nil {
				rows.Close()
				return err
			}
			got = append(got, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if !reflect.DeepEqual(got, want[i]) {
			return fmt.Errorf("query %d: got rows %q, want %q", i+1, got, want[i])
		}
	}
	return nil
}

func TestBE00RuntimePool(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	t.Setenv("LMS_DB_RUNTIME_ROLE", "dexotic_app")
	pool, err := db.Connect(ctx, probeDSN(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const tenantA = "10000000-0000-0000-0000-000000000001"
	const tenantB = "10000000-0000-0000-0000-000000000002"
	var backendPID int
	check := func(scope db.Scope, want [][]string) {
		t.Helper()
		if err := pool.Do(ctx, scope, func(exec db.Executor) error {
			return checkScopedRows(exec, ctx, want, &backendPID)
		}); err != nil {
			t.Fatal(err)
		}
	}
	check(db.Scope{}, make([][]string, 4))
	check(db.Scope{TenantID: uuid.MustParse(tenantA)}, [][]string{{"A private"}, {"125000:IDR"}, {"100"}, nil})

	err = pool.WithTenant(ctx, uuid.MustParse(tenantA), func(exec db.Executor) error {
		tag, err := exec.Exec(ctx,
			`UPDATE public.courses SET title = 'must remain hidden' WHERE tenant_id = $1`, tenantB)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return errors.New("cross-tenant UPDATE affected a row")
		}
		_, err = exec.Exec(ctx, `INSERT INTO public.courses (id, tenant_id, title)
			VALUES (gen_random_uuid(), $1, 'must be denied')`, tenantB)
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" ||
		!strings.Contains(pgErr.Message, "courses") {
		t.Fatalf("expected RLS to reject the other tenant's INSERT; got %v", err)
	}

	check(db.Scope{}, make([][]string, 4))
	check(db.Scope{TenantID: uuid.MustParse(tenantB)}, [][]string{{"B private"}, {"240000:IDR"}, {"50"}, nil})
	check(db.Scope{Platform: true}, [][]string{nil, nil, nil, {"SUP-000001", "SUP-000002"}})
	check(db.Scope{}, make([][]string, 4))
}

//go:build integration

package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type lifecycleTestClock struct{}

func (lifecycleTestClock) Now() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }

type lifecycleTestAuthorizer struct{ err error }

func (a lifecycleTestAuthorizer) AuthorizeLifecycle(_ context.Context, _ pgx.Tx, _, _ uuid.UUID, _ domain.Lifecycle) error {
	return a.err
}

func TestLifecycleTransactionPersistsAuditAndRollsBackFailure(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tenantID, actor := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", actor, actor.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", actor) })
	if _, err := pool.Exec(ctx, "INSERT INTO tenants(id,slug,name,lifecycle) VALUES ($1,$2,'Test','active')", tenantID, "t-"+tenantID.String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=$1", tenantID)
		_, _ = pool.Exec(ctx, "DELETE FROM platform_audit WHERE tenant_id=$1", tenantID)
		_, _ = pool.Exec(ctx, "DELETE FROM tenants WHERE id=$1", tenantID)
	})
	actorContext := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: actor, CorrelationID: "test-correlation"})
	denied := errors.New("denied")
	service := application.NewLifecycleService(NewLifecycleStore(pool, lifecycleTestAuthorizer{err: denied}), lifecycleTestClock{})
	if err := service.Transition(actorContext, tenantID, domain.LifecycleSuspended, "security"); !errors.Is(err, denied) {
		t.Fatalf("authorization error = %v", err)
	}
	service = application.NewLifecycleService(NewLifecycleStore(pool, lifecycleTestAuthorizer{}), lifecycleTestClock{})
	badActorContext := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: uuid.New()})
	if err := service.Transition(badActorContext, tenantID, domain.LifecycleSuspended, "security"); err == nil {
		t.Fatal("expected audit foreign key failure")
	}
	var state string
	var version int
	var auditCount, eventCount int
	if err := pool.QueryRow(ctx, "SELECT lifecycle,aggregate_version,(SELECT count(*) FROM platform_audit WHERE tenant_id=$1),(SELECT count(*) FROM outbox WHERE tenant_id=$1) FROM tenants WHERE id=$1", tenantID).Scan(&state, &version, &auditCount, &eventCount); err != nil {
		t.Fatal(err)
	}
	if state != "active" || version != 1 || auditCount != 0 || eventCount != 0 {
		t.Fatalf("failure did not roll back: %s %d %d %d", state, version, auditCount, eventCount)
	}
	if err := service.Transition(actorContext, tenantID, domain.LifecycleSuspended, "security"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT lifecycle,aggregate_version,(SELECT count(*) FROM platform_audit WHERE tenant_id=$1 AND actor_user_id=$2 AND reason='security' AND correlation_id='test-correlation'),(SELECT count(*) FROM outbox WHERE tenant_id=$1 AND aggregate_version=2 AND event_type='tenant.lifecycle_changed') FROM tenants WHERE id=$1", tenantID, actor).Scan(&state, &version, &auditCount, &eventCount); err != nil {
		t.Fatal(err)
	}
	if state != "suspended" || version != 2 || auditCount != 1 || eventCount != 1 {
		t.Fatalf("incorrect persisted transition: %s %d %d %d", state, version, auditCount, eventCount)
	}
}

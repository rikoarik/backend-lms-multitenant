//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/engagement/application"
	"github.com/dexotic/dexotic-lms/backend/internal/engagement/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type exportLearningGate struct{}

func (exportLearningGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func TestConcurrentExportRequestsReuseOneJob(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires an explicitly configured disposable test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, dsn, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	suffix := uuid.NewString()
	tenantID := createTenant(t, ctx, pool.Inner(), "export-"+suffix)
	actor := authn.Actor{UserID: uuid.New()}
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := pool.Inner().Exec(cleanupCtx, `DELETE FROM tenants WHERE id=$1`, tenantID); err != nil {
			t.Errorf("remove test tenant: %v", err)
		}
		if _, err := pool.Inner().Exec(cleanupCtx, `DELETE FROM users WHERE id=$1`, actor.UserID); err != nil {
			t.Errorf("remove test user: %v", err)
		}
	}()
	if _, err := pool.Inner().Exec(ctx, `INSERT INTO users (id, email, display_name, password_hash, email_verified)
		VALUES ($1,$2,'Test Owner','unused',true)`, actor.UserID, "export-"+suffix+"@example.org"); err != nil {
		t.Fatal(err)
	}

	factory := postgres.NewFactory()
	service := application.NewService(factory, pool, nil, exportLearningGate{})
	access := application.WorkspaceAccess{TenantID: tenantID, Role: "owner"}
	type outcome struct {
		result application.ExportRequestResult
		err    error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			<-start
			result, err := service.RequestExport(ctx, actor, access, "rep_completion", "csv")
			results <- outcome{result, err}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.err != nil || b.err != nil {
		t.Fatalf("concurrent requests: %v; %v", a.err, b.err)
	}
	if a.result.JobID == uuid.Nil || a.result.JobID != b.result.JobID || a.result.Created == b.result.Created {
		t.Fatalf("expected one creation and one reuse of the same job: %+v; %+v", a.result, b.result)
	}
	if err := pool.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actor.UserID}, func(exec db.Executor) error {
		jobs, err := factory.For(exec).Reports().Exports(ctx, tenantID)
		if err == nil && (len(jobs) != 1 || jobs[0].ID != a.result.JobID || jobs[0].State != "queued") {
			t.Errorf("expected one queued job matching the receipts: %+v", jobs)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

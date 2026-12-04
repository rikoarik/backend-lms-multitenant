package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/google/uuid"
)

type branchReaderStub struct {
	called bool
	tenant uuid.UUID
	actor  uuid.UUID
	err    error
}

func (s *branchReaderStub) ListAuthorized(_ context.Context, actor, tenant uuid.UUID, _ int, _ *uuid.UUID) ([]domain.Branch, error) {
	s.called, s.actor, s.tenant = true, actor, tenant
	return []domain.Branch{}, s.err
}

func TestBranchListRequiresVerifiedScope(t *testing.T) {
	reader := &branchReaderStub{}
	service := NewBranchService(reader)
	if _, err := service.List(context.Background(), 0, ""); err == nil || reader.called {
		t.Fatal("missing scope must fail")
	}
	actor, tenant := uuid.New(), uuid.New()
	ctx := tenantctx.WithScope(context.Background(), tenantctx.Scope{TenantID: tenant, ActorUserID: actor})
	_, err := service.List(ctx, 0, "")
	if err != nil || !reader.called || reader.actor != actor || reader.tenant != tenant {
		t.Fatalf("scope mismatch: %v", err)
	}
	failure := errors.New("query failed")
	reader.err = failure
	if _, err := service.List(ctx, 0, ""); !errors.Is(err, failure) {
		t.Fatalf("got %v", err)
	}
}

package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

type branchCreatorStub struct {
	branch domain.Branch
	err    error
}

func (s *branchCreatorStub) CreateAuthorized(_ context.Context, _ uuid.UUID, branch domain.Branch, _, _, _ string) (domain.Branch, error) {
	s.branch = branch
	return branch, s.err
}

func TestCreateBranchRequiresScopeAndValidData(t *testing.T) {
	writer := &branchCreatorStub{}
	service := NewBranchCreationService(writer, time.Now)
	valid := CreateBranchInput{Code: "ABC", Name: "Campus", Timezone: "Asia/Jakarta", IdempotencyKey: "request-1"}
	if _, err := service.Create(context.Background(), valid); err == nil {
		t.Fatal("missing scope accepted")
	}
	tenantID := uuid.New()
	ctx := tenantctx.WithScope(context.Background(), tenantctx.Scope{ActorUserID: uuid.New(), TenantID: tenantID})
	missingKey := valid
	missingKey.IdempotencyKey = " "
	if _, err := service.Create(ctx, missingKey); err == nil || writer.branch.ID != uuid.Nil {
		t.Fatal("missing idempotency key accepted or written")
	}
	bad := valid
	bad.Timezone = "invalid/timezone"
	if _, err := service.Create(ctx, bad); err == nil || writer.branch.ID != uuid.Nil {
		t.Fatal("invalid timezone accepted or written")
	}
	created, err := service.Create(ctx, valid)
	if err != nil || created.ID == uuid.Nil || created.TenantID != tenantID || writer.branch.ID != created.ID {
		t.Fatalf("created=%+v error=%v", created, err)
	}
	failure := errors.New("storage unavailable")
	writer.err = failure
	if _, err := service.Create(ctx, valid); !errors.Is(err, failure) {
		t.Fatalf("error=%v, expected storage error", err)
	}
}

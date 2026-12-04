package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	"github.com/google/uuid"
)

type membershipReaderStub struct {
	tenant uuid.UUID
	err    error
	called bool
}

func (m *membershipReaderStub) ResolveActiveMembership(_ context.Context, _ uuid.UUID, _ string) (uuid.UUID, domain.Lifecycle, error) {
	m.called = true
	return m.tenant, domain.LifecycleActive, m.err
}

type policyStub struct{ err error }

func (p policyStub) CheckTenantAccess(context.Context, uuid.UUID, domain.Lifecycle) error {
	return p.err
}

func TestResolveScopeRequiresMembershipAndPolicy(t *testing.T) {
	reader := &membershipReaderStub{tenant: uuid.New()}
	resolver := NewScopeResolver(reader, policyStub{})
	if _, err := resolver.Resolve(context.Background(), "example"); err == nil || reader.called {
		t.Fatal("missing actor accepted")
	}
	actor := uuid.New()
	ctx := tenantctx.WithScope(context.Background(), tenantctx.Scope{ActorUserID: actor, TenantID: uuid.New(), BranchID: "all"})
	scoped, err := resolver.Resolve(ctx, "example")
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := tenantctx.FromContext(scoped)
	if !ok || scope.ActorUserID != actor || scope.TenantID != reader.tenant || scope.BranchID != "" {
		t.Fatalf("scope=%+v", scope)
	}
	failure := errors.New("policy failed")
	if _, err := NewScopeResolver(reader, policyStub{err: failure}).Resolve(ctx, "example"); !errors.Is(err, failure) {
		t.Fatalf("policy error=%v", err)
	}
	reader.tenant = uuid.Nil
	if _, err := resolver.Resolve(ctx, "example"); err == nil {
		t.Fatal("missing membership accepted")
	}
	if _, err := NewScopeResolver(reader, nil).Resolve(ctx, "example"); err == nil {
		t.Fatal("missing policy accepted")
	}
}

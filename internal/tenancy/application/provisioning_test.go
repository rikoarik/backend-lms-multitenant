package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type provisionTrace struct {
	steps     []string
	failAt    string
	failure   error
	committed bool
}

func (p *provisionTrace) step(name string) error {
	p.steps = append(p.steps, name)
	if p.failAt == name {
		return p.failure
	}
	return nil
}
func (p *provisionTrace) WithinTransaction(_ context.Context, fn func(ProvisioningTransaction) error) error {
	if err := fn(p); err != nil {
		return err
	}
	p.committed = true
	return nil
}
func (p *provisionTrace) VerifyOwner(context.Context, uuid.UUID, string) error {
	return p.step("verify")
}
func (p *provisionTrace) ClaimRequest(context.Context, uuid.UUID, string, string) (*ProvisionReceipt, error) {
	return nil, p.step("claim")
}
func (p *provisionTrace) CompleteRequest(context.Context, uuid.UUID, string, *domain.Tenant) error {
	return p.step("complete")
}
func (p *provisionTrace) CreateTenant(context.Context, *domain.Tenant, uuid.UUID, string, string) error {
	return p.step("tenant")
}
func (p *provisionTrace) SetTenantScope(context.Context, uuid.UUID) error { return p.step("scope") }
func (p *provisionTrace) CreateMembership(context.Context, *domain.Membership) error {
	return p.step("membership")
}
func (p *provisionTrace) InitializeOrganization(context.Context, *domain.Tenant, *domain.Membership, string) error {
	return p.step("organization")
}
func (p *provisionTrace) AppendProvisioned(context.Context, *domain.Tenant, string, string) error {
	return p.step("event")
}

func TestPersistProvisioningStopsOnFailure(t *testing.T) {
	steps := []string{"verify", "claim", "tenant", "scope", "membership", "organization", "event", "complete"}
	tenant := &domain.Tenant{ID: uuid.New(), Slug: "example", Name: "Example", Preset: domain.PresetSchool, Lifecycle: domain.LifecycleTrial}
	owner := &domain.Membership{TenantID: tenant.ID, UserID: uuid.New()}
	request := ProvisionRequestContext{OwnerEmail: "owner@example.org", BranchName: "Campus", ActorRef: "actor", CorrelationID: "correlation", KeyHash: "key", RequestHash: "request"}
	for i, name := range steps {
		t.Run(name, func(t *testing.T) {
			failure := errors.New("step failed")
			trace := &provisionTrace{failAt: name, failure: failure}
			_, err := PersistProvisioning(context.Background(), trace, initialPlanStub{plan: "test"}, tenant, owner, request)
			if !errors.Is(err, failure) || trace.committed || !reflect.DeepEqual(trace.steps, steps[:i+1]) {
				t.Fatalf("steps=%v committed=%v error=%v", trace.steps, trace.committed, err)
			}
		})
	}
	trace := &provisionTrace{}
	if _, err := PersistProvisioning(context.Background(), trace, initialPlanStub{plan: "test"}, tenant, owner, request); err != nil || !trace.committed || !reflect.DeepEqual(trace.steps, steps) {
		t.Fatalf("steps=%v committed=%v error=%v", trace.steps, trace.committed, err)
	}
}

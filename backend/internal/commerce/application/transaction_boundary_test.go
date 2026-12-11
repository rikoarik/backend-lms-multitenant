package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
	"time"
)

type boundaryExecutor struct{ db.Executor }
type boundaryTx struct {
	exec  db.Executor
	calls int
}

func (t *boundaryTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	t.calls++
	return fn(t.exec)
}

type boundaryGrantor struct {
	EnrollmentGrantor
	exec    db.Executor
	failure error
}

func (g *boundaryGrantor) GrantPaidAccess(_ context.Context, exec db.Executor, _, _, _, _ uuid.UUID) error {
	g.exec = exec
	return g.failure
}

func TestWebhookPassesTransactionExecutorAndPropagatesGrantError(t *testing.T) {
	tenant, orderID := uuid.New(), uuid.New()
	repos := &integrityRepos{payment: &domain.Payment{ID: uuid.New(), TenantID: tenant, OrderID: orderID, Provider: "provider", IntentID: "intent"}, order: &domain.Order{ID: orderID, TenantID: tenant, Status: domain.OrderPending, TotalMinor: 500, Currency: "IDR"}}
	event := WebhookEvent{Provider: "provider", EventID: "event", EventType: domain.EventPaymentSucceeded, IntentID: "intent", AmountMinor: 500, Currency: "IDR"}
	exec := &boundaryExecutor{}
	tx := &boundaryTx{exec: exec}
	failure := errors.New("grant failed")
	grantor := &boundaryGrantor{failure: failure}
	svc := NewService(repos, tx, nil, nil, integrityDirectory{tenant}, integrityProvider{event: event}, grantor)
	_, err := svc.Webhook(context.Background(), "tenant", "provider", nil, nil)
	if !errors.Is(err, failure) || tx.calls != 1 || grantor.exec != exec {
		t.Fatalf("err=%v transactions=%d same executor=%v", err, tx.calls, grantor.exec == exec)
	}
}

func (g *boundaryGrantor) RevokePaidAccess(_ context.Context, exec db.Executor, _, _, _, _ uuid.UUID, _ string) error {
	g.exec = exec
	return g.failure
}

type refundBoundaryRepos struct{ *integrityRepos }

func (r refundBoundaryRepos) Refunds() RefundRepo { return boundaryRefunds{} }

type boundaryRefunds struct{ RefundRepo }

func (boundaryRefunds) Total(context.Context, uuid.UUID, uuid.UUID) (int64, error) { return 0, nil }
func (boundaryRefunds) Insert(context.Context, *domain.Refund) error               { return nil }

type refundBoundaryOrders struct{ integrityOrders }

func (r refundBoundaryOrders) SetRefundStatus(context.Context, uuid.UUID, uuid.UUID, string, time.Time) error {
	return nil
}
func (r refundBoundaryRepos) Orders() OrderRepo {
	return refundBoundaryOrders{integrityOrders{r.integrityRepos, nil}}
}

type boundaryProvider struct{ PaymentProvider }

func (boundaryProvider) RefundProvider() (string, bool) { return "provider", false }

func (boundaryProvider) Refund(context.Context, RefundInput) (RefundResult, error) {
	return RefundResult{Status: domain.RefundSucceeded, ProviderRefundID: "refund-123"}, nil
}

type boundaryGate struct{}

func (boundaryGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

type refundBoundaryFactory struct {
	repos Repos
	exec  db.Executor
}

func (f *refundBoundaryFactory) For(exec db.Executor) Repos { f.exec = exec; return f.repos }

func TestRefundPassesTransactionExecutorAndPropagatesRevokeError(t *testing.T) {
	tenant, orderID := uuid.New(), uuid.New()
	repos := &integrityRepos{
		payment: &domain.Payment{
			ID: uuid.New(), TenantID: tenant, OrderID: orderID, Provider: "provider", IntentID: "intent",
			Status: domain.PaymentSucceeded, Currency: "IDR",
		},
		order: &domain.Order{
			ID: orderID, TenantID: tenant, Status: domain.OrderFulfilled, TotalMinor: 500, Currency: "IDR",
		},
	}
	factory := &refundBoundaryFactory{repos: refundBoundaryRepos{repos}}
	exec := &boundaryExecutor{}
	tx := &boundaryTx{exec: exec}
	failure := errors.New("revoke failed")
	grantor := &boundaryGrantor{failure: failure}
	svc := NewService(factory, tx, nil, boundaryGate{}, nil, boundaryProvider{}, grantor)
	_, err := svc.Refund(context.Background(), authn.Actor{UserID: uuid.New()}, WorkspaceAccess{TenantID: tenant, Role: "owner"}, RefundCommand{OrderID: orderID, Reason: "refund requested"})
	if !errors.Is(err, failure) || tx.calls != 1 || grantor.exec != exec || factory.exec != exec {
		t.Fatalf("err=%v transactions=%d", err, tx.calls)
	}
}

func TestOrderedOfferingIDs(t *testing.T) {
	a := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	b := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	got := orderedOfferingIDs([]domain.OrderItem{{OfferingID: b}, {OfferingID: a}, {OfferingID: b}})
	if !reflect.DeepEqual(got, []uuid.UUID{a, b}) {
		t.Fatalf("unexpected lock order: %v", got)
	}
}

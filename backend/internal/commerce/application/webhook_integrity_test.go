package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type integrityProvider struct {
	PaymentProvider
	event WebhookEvent
}

func (p integrityProvider) VerifyWebhook(context.Context, map[string]string, []byte) (WebhookEvent, error) {
	return p.event, nil
}

type integrityDirectory struct{ tenant uuid.UUID }

func (d integrityDirectory) TenantBySlug(context.Context, string) (StorefrontTenant, error) {
	return StorefrontTenant{TenantID: d.tenant}, nil
}

type integrityTx struct{}

func (integrityTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}

type integrityRepos struct {
	Repos
	payment      *domain.Payment
	order        *domain.Order
	outcome      string
	writes       int
	grants       int
	orderLookups int
	claimed      map[string]bool
	inserts      int
}

func (r *integrityRepos) For(db.Executor) Repos    { return r }
func (r *integrityRepos) Payments() PaymentRepo    { return integrityPayments{r, nil} }
func (r *integrityRepos) Orders() OrderRepo        { return integrityOrders{r, nil} }
func (r *integrityRepos) Events() PaymentEventRepo { return integrityEvents{r, nil} }

type integrityPayments struct {
	*integrityRepos
	PaymentRepo
}
type integrityOrders struct {
	*integrityRepos
	OrderRepo
}
type integrityEvents struct {
	*integrityRepos
	PaymentEventRepo
}

func (r integrityPayments) FindByIntent(_ context.Context, tenant uuid.UUID, provider, intent string) (*domain.Payment, error) {
	if r.payment != nil && tenant == r.payment.TenantID && provider == r.payment.Provider && intent == r.payment.IntentID {
		return r.payment, nil
	}
	return nil, nil
}
func (r integrityPayments) FindByOrder(_ context.Context, _ uuid.UUID, id uuid.UUID) (*domain.Payment, error) {
	r.orderLookups++
	if id == r.order.ID {
		return r.payment, nil
	}
	return nil, nil
}
func (r integrityOrders) GetForUpdate(context.Context, uuid.UUID, uuid.UUID) (*domain.Order, error) {
	return r.order, nil
}
func (r integrityEvents) Insert(_ context.Context, event *domain.PaymentEvent) (bool, error) {
	r.inserts++
	if r.claimed == nil {
		r.claimed = make(map[string]bool)
	}
	key := event.Provider + "\x00" + event.EventID
	if r.claimed[key] {
		return false, nil
	}
	r.claimed[key] = true
	return true, nil
}
func (r integrityEvents) MarkOutcome(_ context.Context, _, _ uuid.UUID, outcome string, _ time.Time) error {
	r.outcome = outcome
	return nil
}
func (r integrityPayments) MarkStatus(context.Context, uuid.UUID, uuid.UUID, string, string, time.Time) error {
	r.writes++
	return nil
}
func (r integrityOrders) Cancel(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	r.writes++
	return nil
}

func TestWebhookRejectsConflictingPaymentReferences(t *testing.T) {
	tenant, orderID := uuid.New(), uuid.New()
	payment := &domain.Payment{TenantID: tenant, OrderID: orderID, Provider: "provider-a", IntentID: "intent-a"}
	order := &domain.Order{ID: orderID, TenantID: tenant, Status: domain.OrderPending, TotalMinor: 500, Currency: "IDR"}
	for _, kind := range []string{domain.EventPaymentSucceeded, domain.EventPaymentFailed} {
		for _, tc := range []struct {
			name, provider, intent, order string
		}{
			{"unknown intent with valid order", "provider-a", "other-intent", orderID.String()},
			{"valid intent with conflicting order", "provider-a", "intent-a", uuid.NewString()},
			{"valid intent with malformed order", "provider-a", "intent-a", "invalid"},
			{"different provider and order only", "provider-b", "", orderID.String()},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				repos := &integrityRepos{payment: payment, order: order}
				event := WebhookEvent{Provider: tc.provider, EventID: "event", EventType: kind, IntentID: tc.intent, OrderID: tc.order, AmountMinor: 500, Currency: "IDR"}
				svc := NewService(repos, integrityTx{}, nil, nil, integrityDirectory{tenant}, integrityProvider{event: event}, nil)
				result, err := svc.Webhook(context.Background(), "tenant", tc.provider, nil, []byte(`{}`))
				if tc.name == "unknown intent with valid order" {
					if typed, ok := apperror.As(err); !ok || typed.Code != apperror.CodeUnavailable || !typed.Retryable || repos.inserts != 0 {
						t.Fatalf("expected retryable unresolved target, inserts=%d err=%v", repos.inserts, err)
					}
					return
				}
				if tc.intent == "" {
					if err != nil || result.Outcome != domain.OutcomeRejected || repos.inserts != 0 || repos.writes != 0 {
						t.Fatalf("expected unclaimed rejection, result=%+v inserts=%d err=%v", result, repos.inserts, err)
					}
					return
				}
				if err != nil || result.Outcome != domain.OutcomeRejected || repos.outcome != domain.OutcomeRejected || repos.writes != 0 {
					t.Fatalf("result=%+v outcome=%q writes=%d err=%v", result, repos.outcome, repos.writes, err)
				}
			})
		}
	}
}

func TestWebhookAcceptsMatchingFailureReference(t *testing.T) {
	tenant, orderID := uuid.New(), uuid.New()
	repos := &integrityRepos{
		payment: &domain.Payment{TenantID: tenant, OrderID: orderID, Provider: "provider", IntentID: "intent"},
		order:   &domain.Order{TenantID: tenant, ID: orderID, Status: domain.OrderPending},
	}
	event := WebhookEvent{Provider: "provider", EventID: "event", EventType: domain.EventPaymentFailed, IntentID: "intent", OrderID: orderID.String()}
	svc := NewService(repos, integrityTx{}, nil, nil, integrityDirectory{tenant}, integrityProvider{event: event}, nil)
	result, err := svc.Webhook(context.Background(), "tenant", "provider", nil, []byte(`{}`))
	if err != nil || result.Outcome != domain.OutcomeProcessed || repos.writes != 2 {
		t.Fatalf("result=%+v writes=%d err=%v", result, repos.writes, err)
	}
}

func (r integrityOrders) MarkPaid(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	r.writes++
	return nil
}
func (r integrityOrders) MarkFulfilled(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	r.writes++
	return nil
}
func (r integrityOrders) Items(context.Context, uuid.UUID, uuid.UUID) ([]domain.OrderItem, error) {
	return []domain.OrderItem{{OfferingID: uuid.New()}}, nil
}

type integritySettlements struct {
	*integrityRepos
	SettlementRepo
}

func (r *integrityRepos) Settlements() SettlementRepo { return integritySettlements{r, nil} }
func (r integritySettlements) Insert(context.Context, *domain.Settlement) (bool, error) {
	r.writes++
	return true, nil
}

type integrityGrantor struct {
	*integrityRepos
	EnrollmentGrantor
}

func (g integrityGrantor) GrantPaidAccess(context.Context, db.Executor, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	g.grants++
	return nil
}

func TestWebhookReferenceAndProviderMatrix(t *testing.T) {
	tenant, orderID := uuid.New(), uuid.New()
	for _, kind := range []string{domain.EventPaymentSucceeded, domain.EventPaymentFailed} {
		for _, tc := range []struct {
			name, provider, route, intent, order, outcome string
			denied                                        bool
		}{
			{"no reference", "provider", "provider", "", "", domain.OutcomeRejected, false},
			{"order only", "provider", "provider", "", orderID.String(), domain.OutcomeRejected, false},
			{"intent only", "provider", "provider", "intent", "", domain.OutcomeProcessed, false},
			{"both", "provider", "provider", "intent", orderID.String(), domain.OutcomeProcessed, false},
			{"provider case mismatch", "Provider", "Provider", "intent", "", domain.OutcomeRejected, false},
			{"provider mismatch", "other", "other", "intent", "", domain.OutcomeRejected, false},
			{"route case mismatch", "provider", "Provider", "intent", "", "", true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				repos := &integrityRepos{payment: &domain.Payment{ID: uuid.New(), TenantID: tenant, OrderID: orderID, Provider: "provider", IntentID: "intent"}, order: &domain.Order{ID: orderID, TenantID: tenant, Status: domain.OrderPending, TotalMinor: 500, Currency: "IDR"}}
				event := WebhookEvent{Provider: tc.provider, EventID: "event", EventType: kind, IntentID: tc.intent, OrderID: tc.order, AmountMinor: 500, Currency: "IDR"}
				svc := NewService(repos, integrityTx{}, nil, nil, integrityDirectory{tenant}, integrityProvider{event: event}, integrityGrantor{repos, nil})
				result, err := svc.Webhook(context.Background(), "tenant", tc.route, nil, []byte(`{}`))
				if tc.denied {
					if err == nil || repos.writes != 0 || repos.grants != 0 {
						t.Fatalf("expected denial, result=%+v err=%v", result, err)
					}
					return
				}
				if tc.intent == "" {
					if err != nil || result.Outcome != domain.OutcomeRejected || repos.inserts != 0 || repos.writes != 0 {
						t.Fatalf("expected unclaimed rejection, result=%+v inserts=%d err=%v", result, repos.inserts, err)
					}
					return
				}
				if tc.name == "provider case mismatch" || tc.name == "provider mismatch" {
					if typed, ok := apperror.As(err); !ok || typed.Code != apperror.CodeUnavailable || !typed.Retryable || repos.inserts != 0 {
						t.Fatalf("expected retryable unresolved target, inserts=%d err=%v", repos.inserts, err)
					}
					return
				}
				if err != nil || result.Outcome != tc.outcome || repos.outcome != tc.outcome {
					t.Fatalf("result=%+v recorded=%q err=%v", result, repos.outcome, err)
				}
				if repos.orderLookups != 0 {
					t.Fatal("callback resolved payment by order")
				}
				if tc.outcome == domain.OutcomeRejected && (repos.writes != 0 || repos.grants != 0) {
					t.Fatalf("rejected event mutated payment or grant: writes=%d grants=%d", repos.writes, repos.grants)
				}
				if tc.outcome == domain.OutcomeProcessed && (repos.writes == 0 || (kind == domain.EventPaymentSucceeded && repos.grants != 1)) {
					t.Fatalf("processed event did not transition: writes=%d grants=%d", repos.writes, repos.grants)
				}
			})
		}
	}
}

func TestWebhookUnresolvedTargetDoesNotClaimEvent(t *testing.T) {
	for _, kind := range []string{domain.EventPaymentSucceeded, domain.EventPaymentFailed} {
		for _, scenario := range []string{"payment not committed", "wrong tenant", "order not visible"} {
			t.Run(kind+"/"+scenario, func(t *testing.T) {
				tenant, orderID := uuid.New(), uuid.New()
				payment := &domain.Payment{ID: uuid.New(), TenantID: tenant, OrderID: orderID, Provider: "provider", IntentID: "intent"}
				order := &domain.Order{ID: orderID, TenantID: tenant, Status: domain.OrderPending, TotalMinor: 500, Currency: "IDR"}
				repos := &integrityRepos{payment: payment, order: order}
				requestTenant := tenant
				switch scenario {
				case "payment not committed":
					repos.payment = nil
				case "wrong tenant":
					requestTenant = uuid.New()
				case "order not visible":
					repos.order = nil
				}
				event := WebhookEvent{Provider: "provider", EventID: "event", EventType: kind, IntentID: "intent", OrderID: orderID.String(), AmountMinor: 500, Currency: "IDR"}
				call := func(target uuid.UUID) (WebhookResult, error) {
					svc := NewService(repos, integrityTx{}, nil, nil, integrityDirectory{target}, integrityProvider{event: event}, integrityGrantor{repos, nil})
					return svc.Webhook(context.Background(), "tenant", "provider", nil, []byte(`{}`))
				}
				_, err := call(requestTenant)
				if typed, ok := apperror.As(err); !ok || typed.Code != apperror.CodeUnavailable || !typed.Retryable || repos.inserts != 0 || len(repos.claimed) != 0 || repos.writes != 0 || repos.grants != 0 {
					t.Fatalf("unresolved delivery: err=%v inserts=%d claims=%v writes=%d grants=%d", err, repos.inserts, repos.claimed, repos.writes, repos.grants)
				}
				repos.payment, repos.order = payment, order
				result, err := call(tenant)
				if err != nil || result.Duplicate || result.Outcome != domain.OutcomeProcessed || repos.inserts != 1 || len(repos.claimed) != 1 {
					t.Fatalf("redelivery: result=%+v err=%v inserts=%d claims=%v", result, err, repos.inserts, repos.claimed)
				}
			})
		}
	}
}

func TestEventMatchesPaymentValidReferences(t *testing.T) {
	tenant, orderID := uuid.New(), uuid.New()
	payment := &domain.Payment{TenantID: tenant, OrderID: orderID, Provider: "provider", IntentID: "intent"}
	order := &domain.Order{TenantID: tenant, ID: orderID}
	for _, event := range []WebhookEvent{
		{Provider: "provider", IntentID: "intent"},
		{Provider: "provider", IntentID: "intent", OrderID: orderID.String()},
	} {
		if !eventMatchesPayment(tenant, event, payment, order) {
			t.Fatalf("valid reference rejected: %+v", event)
		}
	}
	if eventMatchesPayment(uuid.New(), WebhookEvent{Provider: "provider", IntentID: "intent"}, payment, order) {
		t.Fatal("different tenant accepted")
	}
}

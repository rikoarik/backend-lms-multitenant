package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// WorkspaceAccess is the verified tenant membership resolved from a slug.
type WorkspaceAccess struct {
	TenantID   uuid.UUID
	TenantSlug string
	TenantName string
	Preset     string
	Lifecycle  string
	Role       string
}

// WorkspaceAccessor resolves authenticated tenant membership; implemented by
// the tenancy module.
type WorkspaceAccessor interface {
	WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (WorkspaceAccess, error)
}

// StorefrontTenant is the minimum public tenant identity needed to resolve a
// storefront or provider webhook. It carries no member data.
type StorefrontTenant struct {
	TenantID uuid.UUID
	Slug     string
	Name     string
}

// StorefrontDirectory resolves a tenant by public slug. The lead adapter backs
// it with a platform-scope tenancy lookup; every commerce query afterwards runs
// under the resolved tenant scope.
type StorefrontDirectory interface {
	TenantBySlug(ctx context.Context, slug string) (StorefrontTenant, error)
}

// Clock supplies the current time for deterministic tests.
type Clock interface{ Now() time.Time }

// Transactor runs fn inside a tenant-scoped transaction.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// ModuleGate checks the existing learning entitlement. WP07 has no separate
// platform module key in this release: a storefront sells learning offerings,
// so the learning entitlement is the authoritative gate (ADR-004, ADR-008).
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// IntentInput asks the provider for a payment intent. Reference is a stable
// server value (order id based); an adapter must use it as the provider-side
// idempotency key so a checkout retry cannot create two charges.
type IntentInput struct {
	TenantID    uuid.UUID
	OrderID     uuid.UUID
	AmountMinor int64
	Currency    string
	Reference   string
}

// Intent is a provider payment intent.
type Intent struct {
	Provider    string
	IntentID    string
	RedirectURL string
	Status      string
}

// WebhookEvent is a provider callback after signature verification. The
// adapter validates the signature; the service never trusts a browser return.
// Financial events require an intent ID identifying a tenant-scoped payment;
// an order ID alone cannot distinguish payment attempts. Provider identifiers
// are exact, case-sensitive values as persisted by the adapter.
type WebhookEvent struct {
	Provider    string
	EventID     string
	EventType   string
	IntentID    string
	OrderID     string
	AmountMinor int64
	Currency    string
	Raw         []byte
}

// RefundInput asks the provider to refund part or all of a captured payment.
type RefundInput struct {
	TenantID       uuid.UUID
	OrderID        uuid.UUID
	IntentID       string
	AmountMinor    int64
	Currency       string
	Reason         string
	IdempotencyKey string
}

// RefundResult is the provider's refund outcome.
type RefundResult struct {
	ProviderRefundID string
	Status           string
}

// PaymentProvider is the WP07 provider boundary. The deterministic stub is for
// tests and local simulation; a real adapter is a G1 decision. The default
// runtime implementation must fail closed with CodeUnavailable.
type PaymentProvider interface {
	CreateIntent(ctx context.Context, in IntentInput) (Intent, error)
	VerifyWebhook(ctx context.Context, headers map[string]string, body []byte) (WebhookEvent, error)
	// RefundProvider identifies the payment provider and mode used by Refund. Empty means unavailable.
	RefundProvider() (name string, simulated bool)
	Refund(ctx context.Context, in RefundInput) (RefundResult, error)
}

// EnrollmentGrantor is the WP07 -> WP04 learning port. Commerce never writes
// course_enrollments or any learning table. The executor is the caller's
// tenant-scoped transaction; implementations must not start another transaction.
type EnrollmentGrantor interface {
	GrantPaidAccess(ctx context.Context, exec db.Executor, tenantID, offeringID, learnerID, orderID uuid.UUID) error
	RevokePaidAccess(ctx context.Context, exec db.Executor, tenantID, offeringID, learnerID, orderID uuid.UUID, reason string) error
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the commerce repositories.
type Repos interface {
	Products() ProductRepo
	Carts() CartRepo
	Orders() OrderRepo
	Payments() PaymentRepo
	Events() PaymentEventRepo
	Refunds() RefundRepo
	Settlements() SettlementRepo
}

// ProductRepo persists catalog listings and their active price.
type ProductRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, statuses []string) ([]domain.Product, error)
	FindBySlug(ctx context.Context, tenantID uuid.UUID, slug string) (*domain.Product, error)
	FindByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Product, error)
	Insert(ctx context.Context, p *domain.Product) error
	Update(ctx context.Context, p *domain.Product) error
	ActivePrice(ctx context.Context, tenantID, productID uuid.UUID) (*domain.Price, error)
	ReplacePrice(ctx context.Context, tenantID, productID uuid.UUID, price *domain.Price) error
}

// CartRepo persists one open cart per buyer and its items.
type CartRepo interface {
	OpenCart(ctx context.Context, tenantID, userID uuid.UUID) (*domain.Cart, error)
	// OpenCartForUpdate serializes edits and conversion of an existing open cart.
	OpenCartForUpdate(ctx context.Context, tenantID, userID uuid.UUID) (*domain.Cart, error)
	Insert(ctx context.Context, c *domain.Cart) error
	Items(ctx context.Context, tenantID, cartID uuid.UUID) ([]domain.CartItem, error)
	Item(ctx context.Context, tenantID, cartID, itemID uuid.UUID) (*domain.CartItem, error)
	ItemByProduct(ctx context.Context, tenantID, cartID, productID uuid.UUID) (*domain.CartItem, error)
	UpsertItem(ctx context.Context, tenantID uuid.UUID, item *domain.CartItem) error
	UpdateQuantity(ctx context.Context, tenantID, cartID, itemID uuid.UUID, quantity int, at time.Time) error
	DeleteItem(ctx context.Context, tenantID, cartID, itemID uuid.UUID) error
	MarkConverted(ctx context.Context, tenantID, cartID uuid.UUID, at time.Time) error
}

// OrderRepo persists orders and immutable snapshots.
type OrderRepo interface {
	Insert(ctx context.Context, o *domain.Order) error
	InsertItem(ctx context.Context, item *domain.OrderItem) error
	FindByIdempotency(ctx context.Context, tenantID, userID uuid.UUID, key string) (*domain.Order, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Order, error)
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Order, error)
	Items(ctx context.Context, tenantID, orderID uuid.UUID) ([]domain.OrderItem, error)
	List(ctx context.Context, tenantID uuid.UUID, userID *uuid.UUID, limit int) ([]domain.Order, error)
	MarkPaid(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error
	MarkFulfilled(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error
	SetRefundStatus(ctx context.Context, tenantID, id uuid.UUID, status string, at time.Time) error
	Cancel(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error
}

// PaymentRepo persists provider intents.
type PaymentRepo interface {
	Insert(ctx context.Context, p *domain.Payment) error
	FindByOrder(ctx context.Context, tenantID, orderID uuid.UUID) (*domain.Payment, error)
	FindByIntent(ctx context.Context, tenantID uuid.UUID, provider, intentID string) (*domain.Payment, error)
	SetIntent(ctx context.Context, tenantID, id uuid.UUID, intentID string, at time.Time) error
	MarkStatus(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
}

// PaymentEventRepo records verified provider callbacks idempotently.
type PaymentEventRepo interface {
	// Insert reports whether the event was new. A duplicate (provider, event_id)
	// returns false without writing.
	Insert(ctx context.Context, e *domain.PaymentEvent) (bool, error)
	Get(ctx context.Context, tenantID uuid.UUID, provider, eventID string) (*domain.PaymentEvent, error)
	MarkOutcome(ctx context.Context, tenantID, id uuid.UUID, outcome string, at time.Time) error
}

// RefundRepo persists refunds and exposes the server-side refunded totals.
type RefundRepo interface {
	Insert(ctx context.Context, r *domain.Refund) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Refund, error)
	MarkStatus(ctx context.Context, tenantID, id uuid.UUID, status, providerRefundID string, at time.Time) error
	// Total sums refunds that are not failed.
	Total(ctx context.Context, tenantID, orderID uuid.UUID) (int64, error)
	ForItem(ctx context.Context, tenantID, orderID, itemID uuid.UUID) (*domain.Refund, error)
}

// SettlementRepo persists the tenant commerce ledger.
type SettlementRepo interface {
	// Insert reports whether the entry was new. The unique (tenant_id, reference)
	// pair makes a replay a no-op instead of a double entry.
	Insert(ctx context.Context, s *domain.Settlement) (bool, error)
	List(ctx context.Context, tenantID uuid.UUID, limit int) ([]domain.Settlement, error)
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models.
// ---------------------------------------------------------------------------

// ProductInput creates or updates a catalog listing and its active price.
type ProductInput struct {
	OfferingID  uuid.UUID
	Slug        string
	Title       string
	Description string
	Status      string
	PriceMinor  int64
	Currency    string
}

// StorefrontView is the public storefront projection.
type StorefrontView struct {
	Tenant   StorefrontTenant
	Products []domain.Product
}

// CartView is the buyer's open cart with current catalog amounts.
type CartView struct {
	Cart          *domain.Cart
	Items         []domain.CartItem
	SubtotalMinor int64
	Currency      string
	Revision      string
}

// CheckoutInput binds a buyer's attempt to the cart snapshot they reviewed.
type CheckoutInput struct {
	IdempotencyKey string
	CartRevision   string
	Provider       string
}

// CheckoutResult reports the idempotent checkout outcome.
type CheckoutResult struct {
	Order       *domain.Order
	Payment     *domain.Payment
	RedirectURL string
	Reused      bool
}

// OrderView includes a refund quote only for eligible owner/admin order reads.
type OrderView struct {
	Order       *domain.Order
	Payment     *domain.Payment
	RefundQuote *RefundQuote
}

type RefundQuote struct {
	PaymentID   uuid.UUID
	AmountMinor int64
	Currency    string
	Simulated   bool
}

// WebhookResult reports a verified callback outcome.
type WebhookResult struct {
	Status    string
	Outcome   string
	Duplicate bool
	OrderID   *uuid.UUID
}

// RefundCommand may carry the payment and amount the caller reviewed.
type RefundCommand struct {
	OrderID           uuid.UUID
	OrderItemID       *uuid.UUID
	ExpectedPaymentID *uuid.UUID
	AmountMinor       *int64
	Reason            string
}

// RefundOutcome reports the financial result and the resulting order state.
type RefundOutcome struct {
	Refund         *domain.Refund
	OrderStatus    string
	RemainingMinor int64
	Simulated      bool
}

// SettlementSummary is the tenant ledger balance.
type SettlementSummary struct {
	Currency       string
	SaleMinor      int64
	RefundMinor    int64
	BalanceMinor   int64
	SettlementRows int
}

// SettlementsView is the admin/owner ledger projection.
type SettlementsView struct {
	Settlements []domain.Settlement
	Summary     SettlementSummary
}

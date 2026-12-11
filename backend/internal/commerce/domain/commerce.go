// Package domain holds the WP07 commerce rules: catalog validation, cart
// input guards, the order state machine, price snapshots, refund arithmetic
// and role policy. It has no HTTP, SQL, provider SDK or tenant lookup.
package domain

import (
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/money"
)

// Product lifecycle. A draft is not sellable; an archived product keeps its
// historical orders readable but cannot be added to a new cart.
const (
	ProductDraft    = "draft"
	ProductActive   = "active"
	ProductArchived = "archived"
)

// Cart lifecycle.
const (
	CartOpen      = "open"
	CartConverted = "converted"
	CartAbandoned = "abandoned"
)

// Order lifecycle. pending -> paid -> fulfilled -> partially_refunded/refunded.
// canceled is only reachable from pending; a paid order must be refunded.
const (
	OrderPending           = "pending"
	OrderPaid              = "paid"
	OrderFulfilled         = "fulfilled"
	OrderPartiallyRefunded = "partially_refunded"
	OrderRefunded          = "refunded"
	OrderCanceled          = "canceled"
)

// Payment lifecycle.
const (
	PaymentPending           = "pending"
	PaymentSucceeded         = "succeeded"
	PaymentFailed            = "failed"
	PaymentPartiallyRefunded = "partially_refunded"
	PaymentRefunded          = "refunded"
)

// LocalStubProvider identifies simulated payments in stored commerce records.
const LocalStubProvider = "local-stub"

func IsRefundableOrderStatus(status string) bool {
	return status == OrderPaid || status == OrderFulfilled || status == OrderPartiallyRefunded
}

func IsRefundablePaymentStatus(status string) bool {
	return status == PaymentSucceeded || status == PaymentPartiallyRefunded
}

// Provider event types understood by this build. Unknown types are recorded
// and ignored, never guessed into a financial mutation.
const (
	EventPaymentSucceeded = "payment.succeeded"
	EventPaymentFailed    = "payment.failed"
)

// Event outcomes.
const (
	OutcomeReceived  = "received"
	OutcomeProcessed = "processed"
	OutcomeIgnored   = "ignored"
	OutcomeRejected  = "rejected"
)

// Refund lifecycle.
const (
	RefundPending   = "pending"
	RefundSucceeded = "succeeded"
	RefundFailed    = "failed"
)

// Settlement kinds.
const (
	SettlementSale       = "sale"
	SettlementRefund     = "refund"
	SettlementAdjustment = "adjustment"
)

// Price is a catalog amount. A checkout snapshots it into order_items.
type Price struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ProductID   uuid.UUID
	AmountMinor int64
	Currency    string
	Active      bool
	CreatedAt   time.Time
}

// Product is a sellable tenant storefront listing.
type Product struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	OfferingID  uuid.UUID
	Slug        string
	Title       string
	Description string
	Status      string
	Price       *Price
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Cart is one buyer's open basket in a tenant.
type Cart struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CartItem is a quantity of one product. Title, unit amount and line amount are
// the current catalog values shown before checkout; they are not the order
// snapshot.
type CartItem struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	CartID          uuid.UUID
	ProductID       uuid.UUID
	OfferingID      uuid.UUID
	Quantity        int
	Title           string
	UnitAmountMinor int64
	LineAmountMinor int64
	Currency        string
	PriceID         uuid.UUID
	ProductStatus   string
}

// Order is the immutable checkout snapshot plus its lifecycle state.
type Order struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	UserID         uuid.UUID
	Status         string
	Currency       string
	TotalMinor     int64
	IdempotencyKey string
	CartRevision   string
	Items          []OrderItem
	CreatedAt      time.Time
	UpdatedAt      time.Time
	PaidAt         *time.Time
	FulfilledAt    *time.Time
	CanceledAt     *time.Time
}

// OrderItem snapshots the title and amount at checkout.
type OrderItem struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	OrderID         uuid.UUID
	ProductID       uuid.UUID
	OfferingID      uuid.UUID
	Title           string
	UnitAmountMinor int64
	Quantity        int
	LineAmountMinor int64
}

// Payment is one provider intent for an order.
type Payment struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	OrderID     uuid.UUID
	Provider    string
	IntentID    string
	Status      string
	AmountMinor int64
	Currency    string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// PaymentEvent is a verified provider callback. The unique (provider, event_id)
// pair makes replay safe.
type PaymentEvent struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	PaymentID   *uuid.UUID
	Provider    string
	EventID     string
	EventType   string
	Outcome     string
	Payload     []byte
	CreatedAt   time.Time
	ProcessedAt *time.Time
}

// Refund is a line-level or full-order refund. Amount is always server-computed.
type Refund struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	OrderID          uuid.UUID
	PaymentID        uuid.UUID
	OrderItemID      *uuid.UUID
	Status           string
	AmountMinor      int64
	Currency         string
	Reason           string
	ProviderRefundID string
	CreatedBy        *uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
	CompletedAt      *time.Time
}

// Settlement is one signed tenant-ledger entry. It is not a SaaS invoice.
type Settlement struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	OrderID     uuid.UUID
	PaymentID   *uuid.UUID
	RefundID    *uuid.UUID
	Kind        string
	Reference   string
	AmountMinor int64
	Currency    string
	CreatedAt   time.Time
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// ValidProductStatus reports the supported catalog states.
func ValidProductStatus(status string) bool {
	switch status {
	case ProductDraft, ProductActive, ProductArchived:
		return true
	default:
		return false
	}
}

// NormalizeProduct trims and validates a catalog listing. The slug is part of
// the public storefront address and is never derived from the title.
func NormalizeProduct(p *Product) error {
	p.Slug = strings.ToLower(strings.TrimSpace(p.Slug))
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	p.Status = strings.TrimSpace(p.Status)
	if p.OfferingID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "offeringId is required")
	}
	if len(p.Slug) < 1 || len(p.Slug) > 80 || !slugRe.MatchString(p.Slug) {
		return apperror.New(apperror.CodeValidation, "slug must be lowercase letters, digits and single dashes (max 80)")
	}
	if p.Title == "" {
		return apperror.New(apperror.CodeValidation, "title is required")
	}
	if utf8.RuneCountInString(p.Title) > 160 {
		return apperror.New(apperror.CodeValidation, "title must be 160 characters or fewer")
	}
	if utf8.RuneCountInString(p.Description) > 5000 {
		return apperror.New(apperror.CodeValidation, "description must be 5000 characters or fewer")
	}
	if !ValidProductStatus(p.Status) {
		return apperror.New(apperror.CodeValidation, "status must be draft, active or archived")
	}
	return nil
}

// NewPrice validates an amount through the shared money package.
func NewPrice(amountMinor int64, currency string) (Price, error) {
	m, err := money.New(amountMinor, strings.ToUpper(strings.TrimSpace(currency)))
	if err != nil {
		return Price{}, err
	}
	return Price{AmountMinor: m.AmountMinor, Currency: m.Currency, Active: true}, nil
}

// ValidQuantity is an input guard, not an entitlement quota.
func ValidQuantity(quantity int) bool {
	return quantity >= 1 && quantity <= 999
}

// ValidateIdempotencyKey requires the client to name a checkout attempt.
func ValidateIdempotencyKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return apperror.New(apperror.CodeValidation, "idempotencyKey is required")
	}
	if len(key) > 128 {
		return apperror.New(apperror.CodeValidation, "idempotencyKey must be 128 characters or fewer")
	}
	return nil
}

var orderTransitions = map[string]map[string]bool{
	OrderPending: {
		OrderPaid:     true,
		OrderCanceled: true,
	},
	OrderPaid: {
		OrderFulfilled:         true,
		OrderPartiallyRefunded: true,
		OrderRefunded:          true,
	},
	OrderFulfilled: {
		OrderPartiallyRefunded: true,
		OrderRefunded:          true,
	},
	OrderPartiallyRefunded: {
		OrderRefunded: true,
	},
	OrderRefunded: {},
	OrderCanceled: {},
}

// ValidOrderStatus reports a known state.
func ValidOrderStatus(status string) bool {
	_, ok := orderTransitions[status]
	return ok
}

// CanTransition reports whether the order state machine allows from -> to.
func CanTransition(from, to string) bool {
	targets, ok := orderTransitions[from]
	if !ok {
		return false
	}
	return targets[to]
}

// ValidateTransition rejects an illegal order transition.
func ValidateTransition(from, to string) error {
	if !ValidOrderStatus(from) || !ValidOrderStatus(to) {
		return apperror.New(apperror.CodeValidation, "unknown order status")
	}
	if !CanTransition(from, to) {
		return apperror.New(apperror.CodeConflict, "illegal order transition "+from+" -> "+to)
	}
	return nil
}

// LineAmount multiplies a unit amount by a positive quantity with overflow
// protection. No floating point is involved.
func LineAmount(unitMinor int64, quantity int) (int64, error) {
	if unitMinor < 0 {
		return 0, apperror.New(apperror.CodeValidation, "unit amount must be >= 0")
	}
	if !ValidQuantity(quantity) {
		return 0, apperror.New(apperror.CodeValidation, "quantity must be between 1 and 999")
	}
	if unitMinor > 0 && int64(quantity) > math.MaxInt64/unitMinor {
		return 0, apperror.New(apperror.CodeValidation, "line amount overflows")
	}
	return unitMinor * int64(quantity), nil
}

// OrderTotal sums snapshotted line amounts with overflow protection.
func OrderTotal(items []OrderItem) (int64, error) {
	if len(items) == 0 {
		return 0, apperror.New(apperror.CodeValidation, "an order needs at least one item")
	}
	var total int64
	for _, item := range items {
		if item.LineAmountMinor < 0 {
			return 0, apperror.New(apperror.CodeValidation, "line amount must be >= 0")
		}
		if total > math.MaxInt64-item.LineAmountMinor {
			return 0, apperror.New(apperror.CodeValidation, "order total overflows")
		}
		total += item.LineAmountMinor
	}
	return total, nil
}

// RemainingRefundable is total - refunded, floored at zero.
func RemainingRefundable(totalMinor, refundedMinor int64) int64 {
	remaining := totalMinor - refundedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

// ValidateRefund rejects a zero, negative and over-refund request. The caller
// computes both totals from server-side rows; a client never supplies the
// remaining balance.
func ValidateRefund(totalMinor, refundedMinor, requestedMinor int64) error {
	if totalMinor < 0 || refundedMinor < 0 {
		return apperror.New(apperror.CodeValidation, "refund totals must be >= 0")
	}
	if refundedMinor > totalMinor {
		return apperror.New(apperror.CodeConflict, "recorded refunds exceed the paid amount")
	}
	if requestedMinor <= 0 {
		return apperror.New(apperror.CodeValidation, "refund amount must be greater than zero")
	}
	if requestedMinor > RemainingRefundable(totalMinor, refundedMinor) {
		return apperror.New(apperror.CodeConflict, "refund exceeds the remaining paid amount")
	}
	return nil
}

// StatusAfterRefund returns the order state once the cumulative refunded amount
// is known.
func StatusAfterRefund(totalMinor, refundedMinor int64) string {
	if refundedMinor >= totalMinor {
		return OrderRefunded
	}
	return OrderPartiallyRefunded
}

// PaymentStatusAfterRefund mirrors StatusAfterRefund for the payment row.
func PaymentStatusAfterRefund(totalMinor, refundedMinor int64) string {
	if refundedMinor >= totalMinor {
		return PaymentRefunded
	}
	return PaymentPartiallyRefunded
}

// Role policy. Products and refunds are owner/admin operations; finance may
// read the ledger. A buyer does not need staff rights to purchase.
func CanManageProducts(role string) bool {
	return role == "owner" || role == "admin"
}

// CanRefund gates a money-moving refund.
func CanRefund(role string) bool {
	return role == "owner" || role == "admin"
}

// CanViewOrders gates the tenant-wide order list and staff order visibility.
// The settlement ledger is stricter: it moves money, so it uses CanRefund.
func CanViewOrders(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin", "finance":
		return true
	default:
		return false
	}
}

// ValidateReason requires an auditable refund reason.
func ValidateReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", apperror.New(apperror.CodeValidation, "reason is required")
	}
	if utf8.RuneCountInString(reason) > 500 {
		return "", apperror.New(apperror.CodeValidation, "reason must be 500 characters or fewer")
	}
	return reason, nil
}

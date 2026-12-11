//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	commerceDomain "github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/commerce/infrastructure/payment"
	commercePostgres "github.com/dexotic/dexotic-lms/backend/internal/commerce/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

const fallbackDSN = "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"

func testDSN() string {
	if v := os.Getenv("LMS_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return fallbackDSN
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

type allowGate struct{}

func (allowGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

type mapDirectory struct {
	tenants map[string]commerceApp.StorefrontTenant
}

func (d mapDirectory) TenantBySlug(_ context.Context, slug string) (commerceApp.StorefrontTenant, error) {
	tenant, ok := d.tenants[slug]
	if !ok {
		return commerceApp.StorefrontTenant{}, apperror.New(apperror.CodeNotFound, "storefront not found")
	}
	return tenant, nil
}

type recordingGrantor struct {
	grants  int
	revokes int
}

func (g *recordingGrantor) GrantPaidAccess(context.Context, db.Executor, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	g.grants++
	return nil
}

func (g *recordingGrantor) RevokePaidAccess(context.Context, db.Executor, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string) error {
	g.revokes++
	return nil
}

func codeOf(err error) apperror.Code {
	typed, ok := apperror.As(err)
	if !ok {
		return ""
	}
	return typed.Code
}

// TestCommerceRLSAndLifecycle proves tenant isolation and the paid lifecycle
// against real PostgreSQL row level security: catalog/cart/checkout under the
// verified tenant scope, an idempotent provider webhook, a refund, and a
// cross-tenant order denial.
func TestCommerceRLSAndLifecycle(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Connect(ctx, testDSN(), 0)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	defer pool.Close()

	suffix := uuid.NewString()[:8]
	tenantA, tenantB := uuid.New(), uuid.New()
	ownerA, learnerA, learnerB := uuid.New(), uuid.New(), uuid.New()

	seed := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Inner().Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	slugA, slugB := "wp07-a-"+suffix, "wp07-b-"+suffix
	seed(`INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'WP07 A'),($3,$4,'WP07 B')`,
		tenantA, slugA, tenantB, slugB)
	t.Cleanup(func() {
		_, _ = pool.Inner().Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Inner().Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3)`, ownerA, learnerA, learnerB)
	})
	seed(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES
		($1,$2,'Owner A','x',true),($3,$4,'Learner A','x',true),($5,$6,'Learner B','x',true)`,
		ownerA, "wp07-owner-"+suffix+"@example.com",
		learnerA, "wp07-a-"+suffix+"@example.com",
		learnerB, "wp07-b-"+suffix+"@example.com")

	grantor := &recordingGrantor{}
	directory := mapDirectory{tenants: map[string]commerceApp.StorefrontTenant{
		slugA: {TenantID: tenantA, Slug: slugA, Name: "WP07 A"},
		slugB: {TenantID: tenantB, Slug: slugB, Name: "WP07 B"},
	}}
	svc := commerceApp.NewService(commercePostgres.NewFactory(), pool, realClock{}, allowGate{},
		directory, payment.NewStub(), grantor)

	ownerAccessA := commerceApp.WorkspaceAccess{TenantID: tenantA, TenantSlug: slugA, Role: "owner"}
	learnerAccessA := commerceApp.WorkspaceAccess{TenantID: tenantA, TenantSlug: slugA, Role: "learner"}
	learnerAccessB := commerceApp.WorkspaceAccess{TenantID: tenantB, TenantSlug: slugB, Role: "learner"}
	ownerAccessB := commerceApp.WorkspaceAccess{TenantID: tenantB, TenantSlug: slugB, Role: "owner"}

	offeringID := uuid.New()
	product, err := svc.CreateProduct(ctx, authn.Actor{UserID: ownerA}, ownerAccessA, commerceApp.ProductInput{
		OfferingID: offeringID, Slug: "wp07-course-" + suffix, Title: "Paid Course",
		Description: "A paid offering", Status: commerceDomain.ProductActive,
		PriceMinor: 250_000, Currency: "IDR",
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}

	// Tenant B cannot see tenant A's catalog or product.
	viewB, err := svc.Storefront(ctx, slugB)
	if err != nil {
		t.Fatalf("storefront B: %v", err)
	}
	if len(viewB.Products) != 0 {
		t.Fatalf("tenant B storefront leaked %d products", len(viewB.Products))
	}
	if _, err := svc.StorefrontProduct(ctx, slugB, product.Slug); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("tenant B read tenant A product: %v", err)
	}

	if _, err := svc.AddCartItem(ctx, authn.Actor{UserID: learnerA}, learnerAccessA, product.ID, 2); err != nil {
		t.Fatalf("add cart item: %v", err)
	}
	cart, err := svc.Cart(ctx, authn.Actor{UserID: learnerA}, learnerAccessA)
	if err != nil {
		t.Fatalf("cart: %v", err)
	}
	if cart.Revision == "" {
		t.Fatal("available cart must carry the displayed revision")
	}
	checkout, err := svc.Checkout(ctx, authn.Actor{UserID: learnerA}, learnerAccessA,
		commerceApp.CheckoutInput{IdempotencyKey: "checkout-" + suffix, CartRevision: cart.Revision})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if checkout.Order.TotalMinor != 500_000 || checkout.Payment.IntentID == "" {
		t.Fatalf("checkout snapshot = %+v payment=%+v", checkout.Order, checkout.Payment)
	}
	orderID := checkout.Order.ID

	// Tenant B cannot read or refund tenant A's order.
	if _, err := svc.Order(ctx, authn.Actor{UserID: learnerB}, learnerAccessB, orderID); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("cross-tenant order read: %v", err)
	}
	if _, err := svc.Refund(ctx, authn.Actor{UserID: ownerA}, ownerAccessB, commerceApp.RefundCommand{
		OrderID: orderID, Reason: "cross tenant",
	}); codeOf(err) != apperror.CodeNotFound {
		t.Fatalf("cross-tenant refund: %v", err)
	}
	// A direct scoped count under tenant B sees no order rows.
	if err := pool.Do(ctx, db.Scope{TenantID: tenantB}, func(exec db.Executor) error {
		var orders, products int
		if err := exec.QueryRow(ctx, `SELECT count(*) FROM orders`).Scan(&orders); err != nil {
			return err
		}
		if err := exec.QueryRow(ctx, `SELECT count(*) FROM commerce_products`).Scan(&products); err != nil {
			return err
		}
		if orders != 0 || products != 0 {
			t.Fatalf("RLS leak: tenant B sees orders=%d products=%d", orders, products)
		}
		return nil
	}); err != nil {
		t.Fatalf("tenant B scope probe: %v", err)
	}

	// A direct cross-tenant INSERT is rejected by the RLS WITH CHECK.
	err = pool.Do(ctx, db.Scope{TenantID: tenantB}, func(exec db.Executor) error {
		_, err := exec.Exec(ctx, `INSERT INTO commerce_products(id,tenant_id,offering_id,slug,title,status)
			VALUES ($1,$2,$3,$4,'Cross','active')`, uuid.New(), tenantA, uuid.New(), "cross-"+suffix)
		return err
	})
	if err == nil {
		t.Fatal("cross-tenant product insert should be rejected by RLS")
	}

	// The signed provider webhook fulfils the order and grants access once.
	eventBody := []byte(`{"eventId":"evt-` + suffix + `","eventType":"payment.succeeded","intentId":"` +
		checkout.Payment.IntentID + `","orderId":"` + orderID.String() +
		`","amountMinor":500000,"currency":"IDR"}`)
	headers := map[string]string{payment.SignatureHeader: payment.NewStub().Sign(eventBody)}
	paid, err := svc.Webhook(ctx, slugA, payment.StubProvider, headers, eventBody)
	if err != nil {
		t.Fatalf("paid webhook: %v", err)
	}
	if paid.Status != commerceDomain.OrderFulfilled || grantor.grants != 1 {
		t.Fatalf("paid result=%+v grants=%d", paid, grantor.grants)
	}

	// A duplicate delivery is a no-op, not a second grant.
	dup, err := svc.Webhook(ctx, slugA, payment.StubProvider, headers, eventBody)
	if err != nil {
		t.Fatalf("duplicate webhook: %v", err)
	}
	if !dup.Duplicate || grantor.grants != 1 {
		t.Fatalf("duplicate result=%+v grants=%d", dup, grantor.grants)
	}

	// Refund the line, which fully refunds the order and revokes access.
	refund, err := svc.Refund(ctx, authn.Actor{UserID: ownerA}, ownerAccessA, commerceApp.RefundCommand{
		OrderID: orderID, OrderItemID: &checkout.Order.Items[0].ID, Reason: "duplicate charge",
	})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refund.OrderStatus != commerceDomain.OrderRefunded || refund.RemainingMinor != 0 || grantor.revokes != 1 {
		t.Fatalf("refund outcome=%+v revokes=%d", refund, grantor.revokes)
	}

	// An over-refund attempt after full refund is a conflict.
	if _, err := svc.Refund(ctx, authn.Actor{UserID: ownerA}, ownerAccessA, commerceApp.RefundCommand{
		OrderID: orderID, Reason: "again",
	}); codeOf(err) != apperror.CodeConflict {
		t.Fatalf("over-refund: %v", err)
	}

	// The tenant ledger is separate from the SaaS ledger and nets to zero.
	ledger, err := svc.Settlements(ctx, authn.Actor{UserID: ownerA}, ownerAccessA, 50)
	if err != nil {
		t.Fatalf("settlements: %v", err)
	}
	if ledger.Summary.SaleMinor != 500_000 || ledger.Summary.RefundMinor != 500_000 || ledger.Summary.BalanceMinor != 0 {
		t.Fatalf("ledger summary = %+v", ledger.Summary)
	}
	if len(ledger.Settlements) != 2 {
		t.Fatalf("ledger rows = %d", len(ledger.Settlements))
	}
}

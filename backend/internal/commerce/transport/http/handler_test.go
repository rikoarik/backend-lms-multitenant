package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	commerceDomain "github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/commerce/infrastructure/payment"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

var (
	testTenantID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	testUserID   = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	testOwnerID  = uuid.MustParse("33333333-3333-3333-3333-333333333333")
	testSlug     = "acme"
	fixedNow     = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return fixedNow }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type fakeGate struct{ on bool }

func (g fakeGate) LearningEnabled(_ context.Context, _, _ uuid.UUID) (bool, error) { return g.on, nil }

type fakeDirectory struct{}

func (fakeDirectory) TenantBySlug(_ context.Context, slug string) (commerceApp.StorefrontTenant, error) {
	if slug != testSlug {
		return commerceApp.StorefrontTenant{}, apperror.New(apperror.CodeNotFound, "storefront not found")
	}
	return commerceApp.StorefrontTenant{TenantID: testTenantID, Slug: testSlug, Name: "Acme"}, nil
}

type fakeAccessor struct{}

func (fakeAccessor) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (commerceApp.WorkspaceAccess, error) {
	return commerceApp.WorkspaceAccess{
		TenantID: testTenantID, TenantSlug: slug, TenantName: "Acme",
		Preset: "school", Lifecycle: "active", Role: actor.DisplayName,
	}, nil
}

type fakeGrantor struct {
	granted map[string]bool
	grants  int
	revokes int
}

func newFakeGrantor() *fakeGrantor { return &fakeGrantor{granted: map[string]bool{}} }

func grantKey(tenantID, offeringID, learnerID uuid.UUID) string {
	return tenantID.String() + "|" + offeringID.String() + "|" + learnerID.String()
}

func (g *fakeGrantor) GrantPaidAccess(_ context.Context, _ db.Executor, tenantID, offeringID, learnerID, _ uuid.UUID) error {
	g.grants++
	g.granted[grantKey(tenantID, offeringID, learnerID)] = true
	return nil
}

func (g *fakeGrantor) RevokePaidAccess(_ context.Context, _ db.Executor, tenantID, offeringID, learnerID, _ uuid.UUID, _ string) error {
	g.revokes++
	delete(g.granted, grantKey(tenantID, offeringID, learnerID))
	return nil
}

// ---------------------------------------------------------------------------
// In-memory repositories. The transport test runs the real application service
// and domain rules without a database.
// ---------------------------------------------------------------------------

type memStore struct {
	products    map[uuid.UUID]*commerceDomain.Product
	prices      map[uuid.UUID]*commerceDomain.Price
	carts       map[uuid.UUID]*commerceDomain.Cart
	items       map[uuid.UUID]*commerceDomain.CartItem
	orders      map[uuid.UUID]*commerceDomain.Order
	orderItems  map[uuid.UUID][]*commerceDomain.OrderItem
	payments    map[uuid.UUID]*commerceDomain.Payment
	events      map[string]*commerceDomain.PaymentEvent
	refunds     map[uuid.UUID]*commerceDomain.Refund
	settlements map[uuid.UUID]*commerceDomain.Settlement
}

func newStore() *memStore {
	return &memStore{
		products: map[uuid.UUID]*commerceDomain.Product{}, prices: map[uuid.UUID]*commerceDomain.Price{},
		carts: map[uuid.UUID]*commerceDomain.Cart{}, items: map[uuid.UUID]*commerceDomain.CartItem{},
		orders: map[uuid.UUID]*commerceDomain.Order{}, orderItems: map[uuid.UUID][]*commerceDomain.OrderItem{},
		payments: map[uuid.UUID]*commerceDomain.Payment{}, events: map[string]*commerceDomain.PaymentEvent{},
		refunds: map[uuid.UUID]*commerceDomain.Refund{}, settlements: map[uuid.UUID]*commerceDomain.Settlement{},
	}
}

type memRepos struct{ s *memStore }

func (r memRepos) Products() commerceApp.ProductRepo       { return memProducts{r.s} }
func (r memRepos) Carts() commerceApp.CartRepo             { return memCarts{r.s} }
func (r memRepos) Orders() commerceApp.OrderRepo           { return memOrders{r.s} }
func (r memRepos) Payments() commerceApp.PaymentRepo       { return memPayments{r.s} }
func (r memRepos) Events() commerceApp.PaymentEventRepo    { return memEvents{r.s} }
func (r memRepos) Refunds() commerceApp.RefundRepo         { return memRefunds{r.s} }
func (r memRepos) Settlements() commerceApp.SettlementRepo { return memSettlements{r.s} }

type memFactory struct{ s *memStore }

func (f memFactory) For(db.Executor) commerceApp.Repos { return memRepos{f.s} }

type memProducts struct{ s *memStore }

func (r memProducts) List(_ context.Context, tenantID uuid.UUID, statuses []string) ([]commerceDomain.Product, error) {
	allowed := map[string]bool{}
	for _, status := range statuses {
		allowed[status] = true
	}
	out := make([]commerceDomain.Product, 0)
	for _, p := range r.s.products {
		if p.TenantID != tenantID {
			continue
		}
		if len(allowed) > 0 && !allowed[p.Status] {
			continue
		}
		copy := *p
		copy.Price = r.s.prices[p.ID]
		out = append(out, copy)
	}
	return out, nil
}

func (r memProducts) FindBySlug(_ context.Context, tenantID uuid.UUID, slug string) (*commerceDomain.Product, error) {
	for _, p := range r.s.products {
		if p.TenantID == tenantID && p.Slug == slug {
			copy := *p
			copy.Price = r.s.prices[p.ID]
			return &copy, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "product not found")
}

func (r memProducts) FindByID(_ context.Context, tenantID, id uuid.UUID) (*commerceDomain.Product, error) {
	p, ok := r.s.products[id]
	if !ok || p.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "product not found")
	}
	copy := *p
	copy.Price = r.s.prices[p.ID]
	return &copy, nil
}

func (r memProducts) Insert(_ context.Context, p *commerceDomain.Product) error {
	for _, existing := range r.s.products {
		if existing.TenantID == p.TenantID && existing.Slug == p.Slug {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	r.s.products[p.ID] = p
	return nil
}

func (r memProducts) Update(_ context.Context, p *commerceDomain.Product) error {
	if _, ok := r.s.products[p.ID]; !ok {
		return apperror.New(apperror.CodeNotFound, "product not found")
	}
	r.s.products[p.ID] = p
	return nil
}

func (r memProducts) ActivePrice(_ context.Context, tenantID, productID uuid.UUID) (*commerceDomain.Price, error) {
	price, ok := r.s.prices[productID]
	if !ok || price.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "price not found")
	}
	return price, nil
}

func (r memProducts) ReplacePrice(_ context.Context, tenantID, productID uuid.UUID, price *commerceDomain.Price) error {
	price.TenantID, price.ProductID = tenantID, productID
	r.s.prices[productID] = price
	return nil
}

type memCarts struct{ s *memStore }

func (r memCarts) open(tenantID, userID uuid.UUID) *commerceDomain.Cart {
	for _, c := range r.s.carts {
		if c.TenantID == tenantID && c.UserID == userID && c.Status == commerceDomain.CartOpen {
			return c
		}
	}
	return nil
}

func (r memCarts) OpenCart(_ context.Context, tenantID, userID uuid.UUID) (*commerceDomain.Cart, error) {
	return r.open(tenantID, userID), nil
}

func (r memCarts) OpenCartForUpdate(_ context.Context, tenantID, userID uuid.UUID) (*commerceDomain.Cart, error) {
	return r.open(tenantID, userID), nil
}

func (r memCarts) Insert(_ context.Context, c *commerceDomain.Cart) error {
	for _, existing := range r.s.carts {
		if existing.TenantID == c.TenantID && existing.UserID == c.UserID && existing.Status == commerceDomain.CartOpen {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	r.s.carts[c.ID] = c
	return nil
}

func (r memCarts) items(tenantID, cartID uuid.UUID) []commerceDomain.CartItem {
	out := make([]commerceDomain.CartItem, 0)
	for _, item := range r.s.items {
		if item.TenantID != tenantID || item.CartID != cartID {
			continue
		}
		product, ok := r.s.products[item.ProductID]
		if !ok {
			continue
		}
		price := r.s.prices[item.ProductID]
		if price == nil {
			continue
		}
		copy := *item
		copy.Title, copy.OfferingID = product.Title, product.OfferingID
		copy.UnitAmountMinor, copy.Currency = price.AmountMinor, price.Currency
		copy.PriceID, copy.ProductStatus = price.ID, product.Status
		out = append(out, copy)
	}
	return out
}

func (r memCarts) Items(_ context.Context, tenantID, cartID uuid.UUID) ([]commerceDomain.CartItem, error) {
	return r.items(tenantID, cartID), nil
}

func (r memCarts) Item(_ context.Context, tenantID, cartID, itemID uuid.UUID) (*commerceDomain.CartItem, error) {
	item, ok := r.s.items[itemID]
	if !ok || item.TenantID != tenantID || item.CartID != cartID {
		return nil, apperror.New(apperror.CodeNotFound, "cart item not found")
	}
	return item, nil
}

func (r memCarts) ItemByProduct(_ context.Context, tenantID, cartID, productID uuid.UUID) (*commerceDomain.CartItem, error) {
	for _, item := range r.s.items {
		if item.TenantID == tenantID && item.CartID == cartID && item.ProductID == productID {
			return item, nil
		}
	}
	return nil, nil
}

func (r memCarts) UpsertItem(_ context.Context, tenantID uuid.UUID, item *commerceDomain.CartItem) error {
	for _, existing := range r.s.items {
		if existing.TenantID == tenantID && existing.CartID == item.CartID && existing.ProductID == item.ProductID {
			existing.Quantity = item.Quantity
			return nil
		}
	}
	item.TenantID = tenantID
	r.s.items[item.ID] = item
	return nil
}

func (r memCarts) UpdateQuantity(_ context.Context, tenantID, cartID, itemID uuid.UUID, quantity int, _ time.Time) error {
	item, ok := r.s.items[itemID]
	if !ok || item.TenantID != tenantID || item.CartID != cartID {
		return apperror.New(apperror.CodeNotFound, "cart item not found")
	}
	item.Quantity = quantity
	return nil
}

func (r memCarts) DeleteItem(_ context.Context, tenantID, cartID, itemID uuid.UUID) error {
	item, ok := r.s.items[itemID]
	if !ok || item.TenantID != tenantID || item.CartID != cartID {
		return apperror.New(apperror.CodeNotFound, "cart item not found")
	}
	delete(r.s.items, itemID)
	return nil
}

func (r memCarts) MarkConverted(_ context.Context, tenantID, cartID uuid.UUID, _ time.Time) error {
	cart, ok := r.s.carts[cartID]
	if !ok || cart.TenantID != tenantID {
		return apperror.New(apperror.CodeNotFound, "cart not found")
	}
	cart.Status = commerceDomain.CartConverted
	return nil
}

type memOrders struct{ s *memStore }

func (r memOrders) Insert(_ context.Context, o *commerceDomain.Order) error {
	for _, existing := range r.s.orders {
		if existing.TenantID == o.TenantID && existing.UserID == o.UserID && existing.IdempotencyKey == o.IdempotencyKey {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	r.s.orders[o.ID] = o
	return nil
}

func (r memOrders) InsertItem(_ context.Context, item *commerceDomain.OrderItem) error {
	r.s.orderItems[item.OrderID] = append(r.s.orderItems[item.OrderID], item)
	return nil
}

func (r memOrders) FindByIdempotency(_ context.Context, tenantID, userID uuid.UUID, key string) (*commerceDomain.Order, error) {
	for _, o := range r.s.orders {
		if o.TenantID == tenantID && o.UserID == userID && o.IdempotencyKey == key {
			copy := *o
			copy.Items = r.items(tenantID, o.ID)
			return &copy, nil
		}
	}
	return nil, nil
}

func (r memOrders) items(tenantID, orderID uuid.UUID) []commerceDomain.OrderItem {
	out := make([]commerceDomain.OrderItem, 0)
	for _, item := range r.s.orderItems[orderID] {
		if item.TenantID == tenantID {
			out = append(out, *item)
		}
	}
	return out
}

func (r memOrders) Get(_ context.Context, tenantID, id uuid.UUID) (*commerceDomain.Order, error) {
	o, ok := r.s.orders[id]
	if !ok || o.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "order not found")
	}
	copy := *o
	return &copy, nil
}

func (r memOrders) GetForUpdate(_ context.Context, tenantID, id uuid.UUID) (*commerceDomain.Order, error) {
	return r.Get(context.Background(), tenantID, id)
}

func (r memOrders) Items(_ context.Context, tenantID, orderID uuid.UUID) ([]commerceDomain.OrderItem, error) {
	return r.items(tenantID, orderID), nil
}

func (r memOrders) List(_ context.Context, tenantID uuid.UUID, userID *uuid.UUID, limit int) ([]commerceDomain.Order, error) {
	out := make([]commerceDomain.Order, 0)
	for _, o := range r.s.orders {
		if o.TenantID != tenantID {
			continue
		}
		if userID != nil && o.UserID != *userID {
			continue
		}
		copy := *o
		copy.Items = r.items(tenantID, o.ID)
		out = append(out, copy)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r memOrders) MarkPaid(_ context.Context, tenantID, id uuid.UUID, at time.Time) error {
	return r.move(tenantID, id, commerceDomain.OrderPaid, &at, nil, nil)
}

func (r memOrders) MarkFulfilled(_ context.Context, tenantID, id uuid.UUID, at time.Time) error {
	return r.move(tenantID, id, commerceDomain.OrderFulfilled, nil, &at, nil)
}

func (r memOrders) SetRefundStatus(_ context.Context, tenantID, id uuid.UUID, status string, _ time.Time) error {
	return r.move(tenantID, id, status, nil, nil, nil)
}

func (r memOrders) Cancel(_ context.Context, tenantID, id uuid.UUID, at time.Time) error {
	return r.move(tenantID, id, commerceDomain.OrderCanceled, nil, nil, &at)
}

func (r memOrders) move(tenantID, id uuid.UUID, status string, paid, fulfilled, canceled *time.Time) error {
	o, ok := r.s.orders[id]
	if !ok || o.TenantID != tenantID {
		return apperror.New(apperror.CodeNotFound, "order not found")
	}
	o.Status = status
	if paid != nil {
		o.PaidAt = paid
	}
	if fulfilled != nil {
		o.FulfilledAt = fulfilled
	}
	if canceled != nil {
		o.CanceledAt = canceled
	}
	return nil
}

type memPayments struct{ s *memStore }

func (r memPayments) Insert(_ context.Context, p *commerceDomain.Payment) error {
	for _, existing := range r.s.payments {
		if existing.TenantID == p.TenantID && existing.Provider == p.Provider &&
			p.IntentID != "" && existing.IntentID == p.IntentID {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	r.s.payments[p.ID] = p
	return nil
}

func (r memPayments) FindByOrder(_ context.Context, tenantID, orderID uuid.UUID) (*commerceDomain.Payment, error) {
	for _, p := range r.s.payments {
		if p.TenantID == tenantID && p.OrderID == orderID {
			return p, nil
		}
	}
	return nil, nil
}

func (r memPayments) FindByIntent(_ context.Context, tenantID uuid.UUID, provider, intentID string) (*commerceDomain.Payment, error) {
	for _, p := range r.s.payments {
		if p.TenantID == tenantID && p.Provider == provider && p.IntentID == intentID {
			return p, nil
		}
	}
	return nil, nil
}

func (r memPayments) SetIntent(_ context.Context, tenantID, id uuid.UUID, intentID string, _ time.Time) error {
	p, ok := r.s.payments[id]
	if !ok || p.TenantID != tenantID {
		return apperror.New(apperror.CodeNotFound, "payment not found")
	}
	p.IntentID = intentID
	return nil
}

func (r memPayments) MarkStatus(_ context.Context, tenantID, id uuid.UUID, from, to string, _ time.Time) error {
	p, ok := r.s.payments[id]
	if !ok || p.TenantID != tenantID {
		return apperror.New(apperror.CodeNotFound, "payment not found")
	}
	if p.Status != from {
		return apperror.New(apperror.CodeConflict, "the payment state changed concurrently")
	}
	p.Status = to
	return nil
}

type memEvents struct{ s *memStore }

func eventKey(provider, eventID string) string { return provider + "|" + eventID }

func (r memEvents) Insert(_ context.Context, e *commerceDomain.PaymentEvent) (bool, error) {
	key := eventKey(e.Provider, e.EventID)
	if _, exists := r.s.events[key]; exists {
		return false, nil
	}
	copy := *e
	r.s.events[key] = &copy
	return true, nil
}

func (r memEvents) Get(_ context.Context, tenantID uuid.UUID, provider, eventID string) (*commerceDomain.PaymentEvent, error) {
	e, ok := r.s.events[eventKey(provider, eventID)]
	if !ok || e.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "payment event not found")
	}
	return e, nil
}

func (r memEvents) MarkOutcome(_ context.Context, tenantID, id uuid.UUID, outcome string, _ time.Time) error {
	for _, e := range r.s.events {
		if e.ID == id && e.TenantID == tenantID {
			e.Outcome = outcome
			return nil
		}
	}
	return apperror.New(apperror.CodeNotFound, "payment event not found")
}

type memRefunds struct{ s *memStore }

func (r memRefunds) Insert(_ context.Context, refund *commerceDomain.Refund) error {
	r.s.refunds[refund.ID] = refund
	return nil
}

func (r memRefunds) Get(_ context.Context, tenantID, id uuid.UUID) (*commerceDomain.Refund, error) {
	refund, ok := r.s.refunds[id]
	if !ok || refund.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "refund not found")
	}
	return refund, nil
}

func (r memRefunds) MarkStatus(_ context.Context, tenantID, id uuid.UUID, status, providerRefundID string, _ time.Time) error {
	refund, ok := r.s.refunds[id]
	if !ok || refund.TenantID != tenantID {
		return apperror.New(apperror.CodeNotFound, "refund not found")
	}
	refund.Status, refund.ProviderRefundID = status, providerRefundID
	return nil
}

func (r memRefunds) Total(_ context.Context, tenantID, orderID uuid.UUID) (int64, error) {
	var total int64
	for _, refund := range r.s.refunds {
		if refund.TenantID == tenantID && refund.OrderID == orderID && refund.Status != commerceDomain.RefundFailed {
			total += refund.AmountMinor
		}
	}
	return total, nil
}

func (r memRefunds) ForItem(_ context.Context, tenantID, orderID, itemID uuid.UUID) (*commerceDomain.Refund, error) {
	for _, refund := range r.s.refunds {
		if refund.TenantID == tenantID && refund.OrderID == orderID && refund.Status != commerceDomain.RefundFailed &&
			refund.OrderItemID != nil && *refund.OrderItemID == itemID {
			return refund, nil
		}
	}
	return nil, nil
}

type memSettlements struct{ s *memStore }

func (r memSettlements) Insert(_ context.Context, s *commerceDomain.Settlement) (bool, error) {
	for _, existing := range r.s.settlements {
		if existing.TenantID == s.TenantID && existing.Reference == s.Reference {
			return false, nil
		}
	}
	r.s.settlements[s.ID] = s
	return true, nil
}

func (r memSettlements) List(_ context.Context, tenantID uuid.UUID, limit int) ([]commerceDomain.Settlement, error) {
	out := make([]commerceDomain.Settlement, 0)
	for _, s := range r.s.settlements {
		if s.TenantID != tenantID {
			continue
		}
		out = append(out, *s)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type harness struct {
	router  chi.Router
	store   *memStore
	grantor *fakeGrantor
	stub    *payment.Stub
}

func newHarness(gate bool) *harness {
	stub := payment.NewStub()
	h := newHarnessWithProvider(gate, stub)
	h.stub = stub
	return h
}

func newHarnessWithProvider(gate bool, provider commerceApp.PaymentProvider) *harness {
	store := newStore()
	grantor := newFakeGrantor()
	svc := commerceApp.NewService(memFactory{store}, fakeTx{}, fixedClock{}, fakeGate{on: gate},
		fakeDirectory{}, provider, grantor)
	handler := NewHandler(svc, fakeAccessor{})

	router := chi.NewRouter()
	handler.PublicRoutes(router)
	router.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				role := strings.TrimSpace(r.Header.Get("X-Test-Role"))
				if role == "" {
					// No test role header: behave like an unauthenticated request.
					next.ServeHTTP(w, r)
					return
				}
				userID := testUserID
				if role == "owner" || role == "admin" || role == "finance" {
					userID = testOwnerID
				}
				actor := authn.Actor{UserID: userID, DisplayName: role, Email: "test@example.com"}
				next.ServeHTTP(w, r.WithContext(authn.WithActor(r.Context(), actor)))
			})
		})
		handler.TenantRoutes(r)
	})
	return &harness{router: router, store: store, grantor: grantor}
}

type apiResponse struct {
	Status int
	Body   []byte
	Data   map[string]any
	Err    map[string]any
}

func (h *harness) do(t *testing.T, method, path, role, body string, headers map[string]string) apiResponse {
	t.Helper()
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		req.Header.Set("X-Test-Role", role)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)

	out := apiResponse{Status: rec.Code, Body: rec.Body.Bytes()}
	var envelope struct {
		Data json.RawMessage `json:"data"`
		Err  map[string]any  `json:"error"`
	}
	if err := json.Unmarshal(out.Body, &envelope); err == nil {
		out.Err = envelope.Err
		if len(envelope.Data) > 0 {
			_ = json.Unmarshal(envelope.Data, &out.Data)
		}
	}
	return out
}

func (h *harness) webhook(t *testing.T, body string, signature string) apiResponse {
	t.Helper()
	return h.do(t, http.MethodPost, "/storefronts/"+testSlug+"/commerce/webhooks/"+payment.StubProvider, "", body,
		map[string]string{payment.SignatureHeader: signature})
}

func expectStatus(t *testing.T, name string, got, want int, resp apiResponse) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status %d want %d body=%s", name, got, want, string(resp.Body))
	}
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestCommercePurchaseFulfilAndRefund(t *testing.T) {
	h := newHarness(true)
	offeringID := uuid.New()

	create := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"intro-course","title":"Intro Course","description":"Start here","status":"active","priceMinor":150000,"currency":"IDR"}`, nil)
	expectStatus(t, "create product", create.Status, http.StatusCreated, create)
	product := create.Data["product"].(map[string]any)
	productID := product["id"].(string)
	if product["price"].(map[string]any)["amountMinor"].(float64) != 150000 {
		t.Fatalf("price not returned: %v", product)
	}

	// A draft cannot be sold; the listing is public only once active.
	public := h.do(t, http.MethodGet, "/storefronts/"+testSlug+"/products", "", "", nil)
	expectStatus(t, "public storefront", public.Status, http.StatusOK, public)
	if len(public.Data["products"].([]any)) != 1 {
		t.Fatalf("storefront products = %v", public.Data["products"])
	}
	detail := h.do(t, http.MethodGet, "/storefronts/"+testSlug+"/products/intro-course", "", "", nil)
	expectStatus(t, "public detail", detail.Status, http.StatusOK, detail)

	// Cart add is idempotent per product: the second add sets the quantity.
	add := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":1}`, nil)
	expectStatus(t, "add to cart", add.Status, http.StatusCreated, add)
	add = h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":2}`, nil)
	expectStatus(t, "re-add to cart", add.Status, http.StatusCreated, add)
	cart := add.Data["cart"].(map[string]any)
	if cart["subtotalMinor"].(float64) != 300000 {
		t.Fatalf("subtotal = %v", cart["subtotalMinor"])
	}
	if len(cart["items"].([]any)) != 1 {
		t.Fatalf("cart items = %v", cart["items"])
	}
	revision := cart["revision"].(string)
	if len(revision) != 64 {
		t.Fatalf("cart revision = %q", revision)
	}

	checkout := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"checkout-1","cartRevision":"`+revision+`"}`, nil)
	expectStatus(t, "checkout", checkout.Status, http.StatusCreated, checkout)
	order := checkout.Data["order"].(map[string]any)
	orderID := order["id"].(string)
	payment := checkout.Data["payment"].(map[string]any)
	intentID := payment["intentId"].(string)
	if order["totalMinor"].(float64) != 300000 || order["status"].(string) != commerceDomain.OrderPending {
		t.Fatalf("order snapshot = %v", order)
	}
	if intentID == "" || checkout.Data["redirectUrl"] == nil {
		t.Fatalf("missing intent/redirect: %v", checkout.Data)
	}

	// The same idempotency key returns the same order, not a second charge.
	repeat := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"checkout-1","cartRevision":"`+revision+`"}`, nil)
	expectStatus(t, "repeated checkout", repeat.Status, http.StatusOK, repeat)
	if repeat.Data["reused"] != true || repeat.Data["order"].(map[string]any)["id"] != orderID {
		t.Fatalf("repeat did not reuse order: %v", repeat.Data)
	}

	// A browser return is not trusted: an unsigned webhook is denied.
	unsigned := h.webhook(t, `{"eventId":"evt-1"}`, "deadbeef")
	expectStatus(t, "unsigned webhook", unsigned.Status, http.StatusForbidden, unsigned)

	// Signed paid callback fulfils the order and grants access.
	eventBody := `{"eventId":"evt-1","eventType":"payment.succeeded","intentId":"` + intentID +
		`","orderId":"` + orderID + `","amountMinor":300000,"currency":"IDR"}`
	paid := h.webhook(t, eventBody, h.stub.Sign([]byte(eventBody)))
	expectStatus(t, "paid webhook", paid.Status, http.StatusOK, paid)
	if paid.Data["status"] != commerceDomain.OrderFulfilled || paid.Data["outcome"] != commerceDomain.OutcomeProcessed {
		t.Fatalf("paid outcome = %v", paid.Data)
	}
	if h.grantor.grants != 1 || !h.grantor.granted[grantKey(testTenantID, offeringID, testUserID)] {
		t.Fatalf("enrollment not granted: grants=%d map=%v", h.grantor.grants, h.grantor.granted)
	}

	// A provider retry of the same event id is a no-op.
	duplicate := h.webhook(t, eventBody, h.stub.Sign([]byte(eventBody)))
	expectStatus(t, "duplicate webhook", duplicate.Status, http.StatusOK, duplicate)
	if duplicate.Data["duplicate"] != true {
		t.Fatalf("duplicate not reported: %v", duplicate.Data)
	}
	if h.grantor.grants != 1 {
		t.Fatalf("duplicate webhook granted twice: %d", h.grantor.grants)
	}

	// Status is readable by the buyer.
	status := h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/checkout/"+orderID, "learner", "", nil)
	expectStatus(t, "checkout status", status.Status, http.StatusOK, status)
	if status.Data["order"].(map[string]any)["status"] != commerceDomain.OrderFulfilled {
		t.Fatalf("status = %v", status.Data["order"])
	}

	// A learner cannot refund, and an arbitrary amount is rejected.
	denied := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/orders/"+orderID+"/refunds", "learner",
		`{"reason":"please refund"}`, nil)
	expectStatus(t, "learner refund denied", denied.Status, http.StatusForbidden, denied)

	items := order["items"].([]any)
	itemID := items[0].(map[string]any)["id"].(string)
	wrong := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/orders/"+orderID+"/refunds", "owner",
		`{"orderItemId":"`+itemID+`","amountMinor":1,"reason":"duplicate charge"}`, nil)
	expectStatus(t, "client amount rejected", wrong.Status, http.StatusConflict, wrong)

	refund := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/orders/"+orderID+"/refunds", "owner",
		`{"orderItemId":"`+itemID+`","reason":"duplicate charge"}`, nil)
	expectStatus(t, "refund", refund.Status, http.StatusCreated, refund)
	if refund.Data["orderStatus"] != commerceDomain.OrderRefunded || refund.Data["remainingMinor"] != float64(0) ||
		refund.Data["simulated"] != true {
		t.Fatalf("refund outcome = %v", refund.Data)
	}
	if h.grantor.revokes != 1 || h.grantor.granted[grantKey(testTenantID, offeringID, testUserID)] {
		t.Fatalf("access not revoked: revokes=%d map=%v", h.grantor.revokes, h.grantor.granted)
	}

	// A second refund is rejected, and so is a refund on a refunded order.
	again := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/orders/"+orderID+"/refunds", "owner",
		`{"reason":"again"}`, nil)
	expectStatus(t, "second refund rejected", again.Status, http.StatusConflict, again)

	// The tenant ledger nets sale minus refund to zero, and reports the rows.
	ledger := h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/settlements", "owner", "", nil)
	expectStatus(t, "settlements", ledger.Status, http.StatusOK, ledger)
	summary := ledger.Data["summary"].(map[string]any)
	if summary["saleMinor"].(float64) != 300000 || summary["refundMinor"].(float64) != 300000 || summary["balanceMinor"].(float64) != 0 {
		t.Fatalf("ledger summary = %v", summary)
	}
}

func TestCheckoutRequiresDisplayedCartRevision(t *testing.T) {
	h := newHarness(true)
	offeringID := uuid.New()
	create := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"revision-course","title":"Revision Course","status":"active","priceMinor":100000,"currency":"IDR"}`, nil)
	expectStatus(t, "create product", create.Status, http.StatusCreated, create)
	productID := create.Data["product"].(map[string]any)["id"].(string)

	first := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":1}`, nil)
	expectStatus(t, "add to cart", first.Status, http.StatusCreated, first)
	reviewed := first.Data["cart"].(map[string]any)["revision"].(string)

	// Editing the cart must invalidate the revision the buyer reviewed.
	edit := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":3}`, nil)
	expectStatus(t, "update cart", edit.Status, http.StatusCreated, edit)
	current := edit.Data["cart"].(map[string]any)["revision"].(string)
	if current == "" || current == reviewed {
		t.Fatalf("cart revision did not change: reviewed=%q current=%q", reviewed, current)
	}

	stale := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"rev-1","cartRevision":"`+reviewed+`"}`, nil)
	expectStatus(t, "stale revision", stale.Status, http.StatusConflict, stale)

	// No order is created and no provider intent is issued for a rejected cart.
	if len(h.store.orders) != 0 {
		t.Fatalf("stale checkout created %d orders", len(h.store.orders))
	}

	fresh := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"rev-1","cartRevision":"`+current+`"}`, nil)
	expectStatus(t, "current revision", fresh.Status, http.StatusCreated, fresh)
	if fresh.Data["order"].(map[string]any)["totalMinor"].(float64) != 300000 {
		t.Fatalf("order total = %v", fresh.Data["order"])
	}

	// A key already spent on one revision cannot be reused for another.
	h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":2}`, nil)
	next := h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/cart", "learner", "", nil)
	expectStatus(t, "reloaded cart", next.Status, http.StatusOK, next)
	nextRevision := next.Data["cart"].(map[string]any)["revision"].(string)
	replayed := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"rev-1","cartRevision":"`+nextRevision+`"}`, nil)
	expectStatus(t, "key bound to another revision", replayed.Status, http.StatusConflict, replayed)
}

func TestCheckoutRejectsCartRepricedSinceDisplay(t *testing.T) {
	h := newHarness(true)
	offeringID := uuid.New()
	create := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"reprice-course","title":"Reprice Course","status":"active","priceMinor":100000,"currency":"IDR"}`, nil)
	expectStatus(t, "create product", create.Status, http.StatusCreated, create)
	productID := create.Data["product"].(map[string]any)["id"].(string)

	add := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":1}`, nil)
	expectStatus(t, "add to cart", add.Status, http.StatusCreated, add)
	displayed := add.Data["cart"].(map[string]any)["revision"].(string)
	if displayed == "" {
		t.Fatal("cart revision was not issued")
	}

	// The seller reprices the listing after the buyer reviewed the total.
	reprice := h.do(t, http.MethodPut, "/tenants/"+testSlug+"/commerce/products/"+productID, "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"reprice-course","title":"Reprice Course","status":"active","priceMinor":150000,"currency":"IDR"}`, nil)
	expectStatus(t, "reprice listing", reprice.Status, http.StatusOK, reprice)

	reloaded := h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/cart", "learner", "", nil)
	expectStatus(t, "reloaded cart", reloaded.Status, http.StatusOK, reloaded)
	current := reloaded.Data["cart"].(map[string]any)["revision"].(string)
	if current == "" || current == displayed {
		t.Fatalf("revision survived a repricing: displayed=%q current=%q", displayed, current)
	}
	if got := reloaded.Data["cart"].(map[string]any)["subtotalMinor"].(float64); got != 150000 {
		t.Fatalf("reloaded subtotal = %v, want 150000", got)
	}

	stale := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"reprice-1","cartRevision":"`+displayed+`"}`, nil)
	expectStatus(t, "stale revision after repricing", stale.Status, http.StatusConflict, stale)
	if len(h.store.orders) != 0 {
		t.Fatalf("rejected repricing created %d orders", len(h.store.orders))
	}

	fresh := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"reprice-1","cartRevision":"`+current+`"}`, nil)
	expectStatus(t, "current revision after repricing", fresh.Status, http.StatusCreated, fresh)
	if got := fresh.Data["order"].(map[string]any)["totalMinor"].(float64); got != 150000 {
		t.Fatalf("order total = %v, want the repriced 150000", got)
	}

	// Checkout converted the cart. Re-adding a listing opens a new cart whose
	// revision cannot replay the spent key.
	readd := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":1}`, nil)
	expectStatus(t, "re-add after checkout", readd.Status, http.StatusCreated, readd)
	nextRevision := readd.Data["cart"].(map[string]any)["revision"].(string)
	if nextRevision == "" || nextRevision == current {
		t.Fatalf("re-added cart reused the old revision: current=%q next=%q", current, nextRevision)
	}

	replayed := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"reprice-1","cartRevision":"`+nextRevision+`"}`, nil)
	expectStatus(t, "spent key on a new cart", replayed.Status, http.StatusConflict, replayed)

	second := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"reprice-2","cartRevision":"`+nextRevision+`"}`, nil)
	expectStatus(t, "second checkout", second.Status, http.StatusCreated, second)
	if len(h.store.orders) != 2 {
		t.Fatalf("orders = %d, want 2", len(h.store.orders))
	}
}

func TestCommerceRoleAndInputGuards(t *testing.T) {
	h := newHarness(true)
	offeringID := uuid.New()
	body := `{"offeringId":"` + offeringID.String() + `","slug":"guarded","title":"Guarded","status":"active","priceMinor":1000,"currency":"IDR"}`

	expectStatus(t, "learner cannot create product",
		h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "learner", body, nil).Status,
		http.StatusForbidden, apiResponse{})
	expectStatus(t, "finance cannot create product",
		h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "finance", body, nil).Status,
		http.StatusForbidden, apiResponse{})
	expectStatus(t, "finance cannot read the settlement ledger",
		h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/settlements", "finance", "", nil).Status,
		http.StatusForbidden, apiResponse{})
	expectStatus(t, "learner cannot read the settlement ledger",
		h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/settlements", "learner", "", nil).Status,
		http.StatusForbidden, apiResponse{})

	invalid := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"Bad Slug","title":"Bad","status":"active","priceMinor":1000,"currency":"IDR"}`, nil)
	expectStatus(t, "invalid slug", invalid.Status, http.StatusBadRequest, invalid)

	unknown := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"unknown-field","title":"X","status":"active","priceMinor":1000,"currency":"IDR","cost":1}`, nil)
	expectStatus(t, "unknown field", unknown.Status, http.StatusBadRequest, unknown)

	expectStatus(t, "unauthenticated cart",
		h.do(t, http.MethodGet, "/tenants/"+testSlug+"/commerce/cart", "", "", nil).Status,
		http.StatusForbidden, apiResponse{})

	missingRevision := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner", `{"idempotencyKey":"no-cart"}`, nil)
	expectStatus(t, "missing cart revision", missingRevision.Status, http.StatusBadRequest, missingRevision)

	empty := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"no-cart","cartRevision":"`+strings.Repeat("0", 64)+`"}`, nil)
	expectStatus(t, "empty cart checkout", empty.Status, http.StatusConflict, empty)

	missingKey := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner", `{}`, nil)
	expectStatus(t, "missing idempotency key", missingKey.Status, http.StatusBadRequest, missingKey)
}

func TestCommerceFailsClosedWithoutGate(t *testing.T) {
	h := newHarness(false)
	offeringID := uuid.New()
	created := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"gated","title":"Gated","status":"active","priceMinor":1000,"currency":"IDR"}`, nil)
	expectStatus(t, "disabled module denies catalog", created.Status, http.StatusForbidden, created)
}

func TestCommerceUnknownWebhookEventIgnoredAndMismatchRejected(t *testing.T) {
	h := newHarness(true)
	offeringID := uuid.New()
	created := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/products", "owner",
		`{"offeringId":"`+offeringID.String()+`","slug":"event-course","title":"Event","status":"active","priceMinor":2000,"currency":"IDR"}`, nil)
	expectStatus(t, "product", created.Status, http.StatusCreated, created)
	productID := created.Data["product"].(map[string]any)["id"].(string)
	add := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/cart/items", "learner",
		`{"productId":"`+productID+`","quantity":1}`, nil)
	revision := add.Data["cart"].(map[string]any)["revision"].(string)
	checkout := h.do(t, http.MethodPost, "/tenants/"+testSlug+"/commerce/checkout", "learner",
		`{"idempotencyKey":"event-1","cartRevision":"`+revision+`"}`, nil)
	expectStatus(t, "checkout", checkout.Status, http.StatusCreated, checkout)
	orderID := checkout.Data["order"].(map[string]any)["id"].(string)
	intentID := checkout.Data["payment"].(map[string]any)["intentId"].(string)

	// An unknown event type is recorded and ignored, never guessed into money.
	unknownBody := `{"eventId":"evt-unknown","eventType":"payment.disputed","intentId":"` + intentID +
		`","orderId":"` + orderID + `","amountMinor":2000,"currency":"IDR"}`
	ignored := h.webhook(t, unknownBody, h.stub.Sign([]byte(unknownBody)))
	expectStatus(t, "unknown event", ignored.Status, http.StatusOK, ignored)
	if ignored.Data["outcome"] != commerceDomain.OutcomeIgnored {
		t.Fatalf("unknown outcome = %v", ignored.Data)
	}

	// A paid event with the wrong amount is rejected and does not grant access.
	wrongBody := `{"eventId":"evt-wrong","eventType":"payment.succeeded","intentId":"` + intentID +
		`","orderId":"` + orderID + `","amountMinor":1999,"currency":"IDR"}`
	rejected := h.webhook(t, wrongBody, h.stub.Sign([]byte(wrongBody)))
	expectStatus(t, "amount mismatch", rejected.Status, http.StatusOK, rejected)
	if rejected.Data["outcome"] != commerceDomain.OutcomeRejected {
		t.Fatalf("mismatch outcome = %v", rejected.Data)
	}
	if h.grantor.grants != 0 {
		t.Fatalf("mismatched payment granted access: %d", h.grantor.grants)
	}
}

func TestCommerceProviderNilFailsClosed(t *testing.T) {
	store := newStore()
	svc := commerceApp.NewService(memFactory{store}, fakeTx{}, fixedClock{}, fakeGate{on: true},
		fakeDirectory{}, nil, newFakeGrantor())
	_, err := svc.Checkout(context.Background(), authn.Actor{UserID: testUserID}, commerceApp.WorkspaceAccess{TenantID: testTenantID, Role: "learner"},
		commerceApp.CheckoutInput{IdempotencyKey: "k", CartRevision: strings.Repeat("0", 64)})
	typed, ok := apperror.As(err)
	if !ok || typed.Code != apperror.CodeUnavailable {
		t.Fatalf("expected unavailable, got %v", err)
	}
}

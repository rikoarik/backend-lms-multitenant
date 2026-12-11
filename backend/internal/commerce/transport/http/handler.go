// Package http exposes the WP07 commerce use cases. Business rules live in the
// application/domain layers; handlers resolve verified scope, decode input and
// map results.
package http

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	commerceDomain "github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires commerce use cases to HTTP.
type Handler struct {
	svc        *commerceApp.Service
	workspaces commerceApp.WorkspaceAccessor
}

// NewHandler builds the commerce transport.
func NewHandler(svc *commerceApp.Service, workspaces commerceApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// PublicRoutes mounts anonymous storefront and provider webhook routes. They
// expose only active listings and never member data; the webhook relies on the
// provider adapter for signature verification.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/storefronts/{tenantSlug}/products", h.Storefront)
	r.Get("/storefronts/{tenantSlug}/products/{productSlug}", h.StorefrontProduct)
	r.Post("/storefronts/{tenantSlug}/commerce/webhooks/{provider}", h.Webhook)
}

// TenantRoutes mounts authenticated commerce routes. Every route resolves the
// verified workspace and enforces role policy in the application layer.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/commerce/products", h.Products)
	r.Post("/tenants/{tenantSlug}/commerce/products", h.CreateProduct)
	r.Put("/tenants/{tenantSlug}/commerce/products/{productId}", h.UpdateProduct)

	r.Get("/tenants/{tenantSlug}/commerce/cart", h.Cart)
	r.Post("/tenants/{tenantSlug}/commerce/cart/items", h.AddCartItem)
	r.Put("/tenants/{tenantSlug}/commerce/cart/items/{itemId}", h.UpdateCartItem)
	r.Delete("/tenants/{tenantSlug}/commerce/cart/items/{itemId}", h.RemoveCartItem)

	r.Post("/tenants/{tenantSlug}/commerce/checkout", h.Checkout)
	r.Get("/tenants/{tenantSlug}/commerce/checkout/{orderId}", h.CheckoutStatus)

	r.Get("/tenants/{tenantSlug}/commerce/orders", h.Orders)
	r.Get("/tenants/{tenantSlug}/commerce/orders/{orderId}", h.Order)
	r.Post("/tenants/{tenantSlug}/commerce/orders/{orderId}/refunds", h.Refund)
	r.Get("/tenants/{tenantSlug}/commerce/settlements", h.Settlements)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (commerceApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return commerceApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return commerceApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return commerceApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	return access, actor, true
}

func parseUUID(w http.ResponseWriter, r *http.Request, raw, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be a valid id"))
		return uuid.Nil, false
	}
	return id, true
}

func parseLimit(r *http.Request) int {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0
	}
	return n
}

func timeRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func uuidPtr(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type scopeDTO struct {
	TenantName string `json:"tenantName"`
	Slug       string `json:"slug"`
	Preset     string `json:"preset"`
	Lifecycle  string `json:"lifecycle"`
	Role       string `json:"role"`
}

func scopeOf(a commerceApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type priceDTO struct {
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

type productDTO struct {
	ID          string    `json:"id"`
	OfferingID  string    `json:"offeringId"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Price       *priceDTO `json:"price"`
	CreatedAt   string    `json:"createdAt"`
	UpdatedAt   string    `json:"updatedAt"`
}

func productOf(p commerceDomain.Product) productDTO {
	out := productDTO{
		ID: p.ID.String(), OfferingID: p.OfferingID.String(), Slug: p.Slug, Title: p.Title,
		Description: p.Description, Status: p.Status,
		CreatedAt: timeRFC3339(p.CreatedAt), UpdatedAt: timeRFC3339(p.UpdatedAt),
	}
	if p.Price != nil {
		out.Price = &priceDTO{AmountMinor: p.Price.AmountMinor, Currency: p.Price.Currency}
	}
	return out
}

type cartItemDTO struct {
	ID              string `json:"id"`
	ProductID       string `json:"productId"`
	OfferingID      string `json:"offeringId"`
	Title           string `json:"title"`
	Quantity        int    `json:"quantity"`
	UnitAmountMinor int64  `json:"unitAmountMinor"`
	LineAmountMinor int64  `json:"lineAmountMinor"`
	Currency        string `json:"currency"`
}

type cartDTO struct {
	ID            string        `json:"id"`
	Status        string        `json:"status"`
	Items         []cartItemDTO `json:"items"`
	SubtotalMinor int64         `json:"subtotalMinor"`
	Currency      string        `json:"currency"`
	Revision      string        `json:"revision"`
}

func cartOf(v commerceApp.CartView) cartDTO {
	out := cartDTO{Items: make([]cartItemDTO, 0, len(v.Items)), SubtotalMinor: v.SubtotalMinor, Currency: v.Currency, Revision: v.Revision}
	if v.Cart != nil {
		out.ID, out.Status = v.Cart.ID.String(), v.Cart.Status
	}
	for _, item := range v.Items {
		out.Items = append(out.Items, cartItemDTO{
			ID: item.ID.String(), ProductID: item.ProductID.String(), OfferingID: item.OfferingID.String(),
			Title: item.Title, Quantity: item.Quantity, UnitAmountMinor: item.UnitAmountMinor,
			LineAmountMinor: item.LineAmountMinor, Currency: item.Currency,
		})
	}
	return out
}

type orderItemDTO struct {
	ID              string `json:"id"`
	ProductID       string `json:"productId"`
	OfferingID      string `json:"offeringId"`
	Title           string `json:"title"`
	Quantity        int    `json:"quantity"`
	UnitAmountMinor int64  `json:"unitAmountMinor"`
	LineAmountMinor int64  `json:"lineAmountMinor"`
}

type paymentDTO struct {
	Provider    string `json:"provider"`
	IntentID    string `json:"intentId"`
	Status      string `json:"status"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

func paymentOf(p *commerceDomain.Payment) *paymentDTO {
	if p == nil {
		return nil
	}
	return &paymentDTO{
		Provider: p.Provider, IntentID: p.IntentID, Status: p.Status,
		AmountMinor: p.AmountMinor, Currency: p.Currency,
	}
}

type refundQuoteDTO struct {
	PaymentID   string `json:"paymentId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
	Simulated   bool   `json:"simulated"`
}

type orderDTO struct {
	ID          string          `json:"id"`
	UserID      string          `json:"userId"`
	Status      string          `json:"status"`
	Currency    string          `json:"currency"`
	TotalMinor  int64           `json:"totalMinor"`
	Items       []orderItemDTO  `json:"items"`
	Payment     *paymentDTO     `json:"payment"`
	RefundQuote *refundQuoteDTO `json:"refundQuote,omitempty"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
	PaidAt      *string         `json:"paidAt"`
	FulfilledAt *string         `json:"fulfilledAt"`
	CanceledAt  *string         `json:"canceledAt"`
}

func orderOf(v commerceApp.OrderView) orderDTO {
	o := v.Order
	out := orderDTO{
		ID: o.ID.String(), UserID: o.UserID.String(), Status: o.Status, Currency: o.Currency,
		TotalMinor: o.TotalMinor, Items: make([]orderItemDTO, 0, len(o.Items)),
		Payment: paymentOf(v.Payment), CreatedAt: timeRFC3339(o.CreatedAt), UpdatedAt: timeRFC3339(o.UpdatedAt),
		PaidAt: timePtr(o.PaidAt), FulfilledAt: timePtr(o.FulfilledAt), CanceledAt: timePtr(o.CanceledAt),
	}
	if q := v.RefundQuote; q != nil {
		out.RefundQuote = &refundQuoteDTO{
			PaymentID: q.PaymentID.String(), AmountMinor: q.AmountMinor, Currency: q.Currency, Simulated: q.Simulated,
		}
	}
	for _, item := range o.Items {
		out.Items = append(out.Items, orderItemDTO{
			ID: item.ID.String(), ProductID: item.ProductID.String(), OfferingID: item.OfferingID.String(),
			Title: item.Title, Quantity: item.Quantity, UnitAmountMinor: item.UnitAmountMinor,
			LineAmountMinor: item.LineAmountMinor,
		})
	}
	return out
}

type refundDTO struct {
	ID               string  `json:"id"`
	OrderID          string  `json:"orderId"`
	PaymentID        string  `json:"paymentId"`
	OrderItemID      *string `json:"orderItemId"`
	Status           string  `json:"status"`
	AmountMinor      int64   `json:"amountMinor"`
	Currency         string  `json:"currency"`
	Reason           string  `json:"reason"`
	ProviderRefundID string  `json:"providerRefundId"`
	CreatedAt        string  `json:"createdAt"`
	CompletedAt      *string `json:"completedAt"`
}

type settlementDTO struct {
	ID          string  `json:"id"`
	OrderID     string  `json:"orderId"`
	PaymentID   *string `json:"paymentId"`
	RefundID    *string `json:"refundId"`
	Kind        string  `json:"kind"`
	Reference   string  `json:"reference"`
	AmountMinor int64   `json:"amountMinor"`
	Currency    string  `json:"currency"`
	CreatedAt   string  `json:"createdAt"`
}

type settlementSummaryDTO struct {
	Currency       string `json:"currency"`
	SaleMinor      int64  `json:"saleMinor"`
	RefundMinor    int64  `json:"refundMinor"`
	BalanceMinor   int64  `json:"balanceMinor"`
	SettlementRows int    `json:"settlementRows"`
}

// ---------------------------------------------------------------------------
// Storefront
// ---------------------------------------------------------------------------

type storefrontDTO struct {
	Tenant   storefrontTenantDTO `json:"tenant"`
	Products []productDTO        `json:"products"`
}

type storefrontTenantDTO struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Storefront lists the public catalog of one tenant.
func (h *Handler) Storefront(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.Storefront(r.Context(), chi.URLParam(r, "tenantSlug"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := storefrontDTO{
		Tenant:   storefrontTenantDTO{Slug: view.Tenant.Slug, Name: view.Tenant.Name},
		Products: make([]productDTO, 0, len(view.Products)),
	}
	for _, p := range view.Products {
		out.Products = append(out.Products, productOf(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// StorefrontProduct returns one public listing by slug.
func (h *Handler) StorefrontProduct(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.StorefrontProduct(r.Context(), chi.URLParam(r, "tenantSlug"), chi.URLParam(r, "productSlug"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if len(view.Products) == 0 {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeNotFound, "storefront product not found"))
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"tenant":  storefrontTenantDTO{Slug: view.Tenant.Slug, Name: view.Tenant.Name},
		"product": productOf(view.Products[0]),
	})
}

// ---------------------------------------------------------------------------
// Catalog administration
// ---------------------------------------------------------------------------

type productsDTO struct {
	Scope    scopeDTO     `json:"scope"`
	Products []productDTO `json:"products"`
}

// Products lists the staff catalog.
func (h *Handler) Products(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var statuses []string
	if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				statuses = append(statuses, part)
			}
		}
	}
	products, err := h.svc.ListProducts(r.Context(), actor, access, statuses)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := productsDTO{Scope: scopeOf(access), Products: make([]productDTO, 0, len(products))}
	for _, p := range products {
		out.Products = append(out.Products, productOf(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type productInput struct {
	OfferingID  string `json:"offeringId"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	PriceMinor  int64  `json:"priceMinor"`
	Currency    string `json:"currency"`
}

func productInputOf(in productInput) (commerceApp.ProductInput, error) {
	var offeringID uuid.UUID
	if strings.TrimSpace(in.OfferingID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(in.OfferingID))
		if err != nil || id == uuid.Nil {
			return commerceApp.ProductInput{}, apperror.New(apperror.CodeValidation, "offeringId must be a valid id")
		}
		offeringID = id
	}
	return commerceApp.ProductInput{
		OfferingID: offeringID, Slug: in.Slug, Title: in.Title, Description: in.Description,
		Status: in.Status, PriceMinor: in.PriceMinor, Currency: in.Currency,
	}, nil
}

// CreateProduct creates a listing and its first price.
func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in productInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	cmd, err := productInputOf(in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	product, err := h.svc.CreateProduct(r.Context(), actor, access, cmd)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "product": productOf(*product),
	})
}

// UpdateProduct edits mutable listing fields.
func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "productId"), "productId")
	if !ok {
		return
	}
	var in productInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	cmd, err := productInputOf(in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	product, err := h.svc.UpdateProduct(r.Context(), actor, access, id, cmd)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "product": productOf(*product),
	})
}

// ---------------------------------------------------------------------------
// Cart
// ---------------------------------------------------------------------------

type cartViewDTO struct {
	Scope scopeDTO `json:"scope"`
	Cart  cartDTO  `json:"cart"`
}

// Cart returns the caller's open cart without writing.
func (h *Handler) Cart(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Cart(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, cartViewDTO{Scope: scopeOf(access), Cart: cartOf(view)})
}

type addCartItemInput struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// AddCartItem adds a product to the caller's cart.
func (h *Handler) AddCartItem(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in addCartItemInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	productID, ok := parseUUID(w, r, in.ProductID, "productId")
	if !ok {
		return
	}
	view, err := h.svc.AddCartItem(r.Context(), actor, access, productID, in.Quantity)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, cartViewDTO{Scope: scopeOf(access), Cart: cartOf(view)})
}

type quantityInput struct {
	Quantity int `json:"quantity"`
}

// UpdateCartItem sets an item quantity.
func (h *Handler) UpdateCartItem(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	itemID, ok := parseUUID(w, r, chi.URLParam(r, "itemId"), "itemId")
	if !ok {
		return
	}
	var in quantityInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.UpdateCartItem(r.Context(), actor, access, itemID, in.Quantity)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, cartViewDTO{Scope: scopeOf(access), Cart: cartOf(view)})
}

// RemoveCartItem removes one item from the caller's cart.
func (h *Handler) RemoveCartItem(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	itemID, ok := parseUUID(w, r, chi.URLParam(r, "itemId"), "itemId")
	if !ok {
		return
	}
	view, err := h.svc.RemoveCartItem(r.Context(), actor, access, itemID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, cartViewDTO{Scope: scopeOf(access), Cart: cartOf(view)})
}

// ---------------------------------------------------------------------------
// Checkout and orders
// ---------------------------------------------------------------------------

type checkoutInput struct {
	IdempotencyKey string `json:"idempotencyKey"`
	CartRevision   string `json:"cartRevision"`
	Provider       string `json:"provider"`
}

type checkoutDTO struct {
	Scope       scopeDTO    `json:"scope"`
	Order       orderDTO    `json:"order"`
	Payment     *paymentDTO `json:"payment"`
	RedirectURL string      `json:"redirectUrl,omitempty"`
	Reused      bool        `json:"reused"`
}

// Checkout creates the order snapshot and provider intent.
func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in checkoutInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.Checkout(r.Context(), actor, access, commerceApp.CheckoutInput{
		IdempotencyKey: in.IdempotencyKey, CartRevision: in.CartRevision, Provider: in.Provider,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	httpapi.WriteJSON(w, r, status, checkoutDTO{
		Scope:       scopeOf(access),
		Order:       orderOf(commerceApp.OrderView{Order: result.Order, Payment: result.Payment}),
		Payment:     paymentOf(result.Payment),
		RedirectURL: result.RedirectURL,
		Reused:      result.Reused,
	})
}

// CheckoutStatus returns the order and payment for one checkout.
func (h *Handler) CheckoutStatus(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	orderID, ok := parseUUID(w, r, chi.URLParam(r, "orderId"), "orderId")
	if !ok {
		return
	}
	view, err := h.svc.CheckoutOrder(r.Context(), actor, access, orderID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, checkoutDTO{
		Scope: scopeOf(access), Order: orderOf(view), Payment: paymentOf(view.Payment),
	})
}

type ordersDTO struct {
	Scope  scopeDTO   `json:"scope"`
	Orders []orderDTO `json:"orders"`
}

// Orders lists the caller's orders, or the tenant's for staff.
func (h *Handler) Orders(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	all := strings.TrimSpace(r.URL.Query().Get("scope")) == "tenant"
	var userID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("userId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid userId filter"))
			return
		}
		userID = &id
	}
	orders, err := h.svc.Orders(r.Context(), actor, access, all, userID, parseLimit(r))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := ordersDTO{Scope: scopeOf(access), Orders: make([]orderDTO, 0, len(orders))}
	for _, order := range orders {
		out.Orders = append(out.Orders, orderOf(order))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// Order returns one order to its buyer or to staff.
func (h *Handler) Order(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	orderID, ok := parseUUID(w, r, chi.URLParam(r, "orderId"), "orderId")
	if !ok {
		return
	}
	view, err := h.svc.Order(r.Context(), actor, access, orderID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "order": orderOf(view),
	})
}

// ---------------------------------------------------------------------------
// Webhook
// ---------------------------------------------------------------------------

type webhookDTO struct {
	Status    string  `json:"status"`
	Outcome   string  `json:"outcome"`
	Duplicate bool    `json:"duplicate"`
	OrderID   *string `json:"orderId"`
}

// Webhook receives a provider callback. The adapter verifies the signature from
// the raw body and headers; the handler never parses a browser return.
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpapi.MaxBodyBytes))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "the webhook body is too large or unreadable"))
		return
	}
	headers := make(map[string]string, len(r.Header))
	for key, values := range r.Header {
		if len(values) > 0 {
			headers[strings.ToLower(key)] = values[0]
		}
	}
	result, err := h.svc.Webhook(r.Context(), chi.URLParam(r, "tenantSlug"), chi.URLParam(r, "provider"), headers, body)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var orderID *string
	if result.OrderID != nil {
		id := result.OrderID.String()
		orderID = &id
	}
	httpapi.WriteJSON(w, r, http.StatusOK, webhookDTO{
		Status: result.Status, Outcome: result.Outcome, Duplicate: result.Duplicate, OrderID: orderID,
	})
}

// ---------------------------------------------------------------------------
// Refunds and settlements
// ---------------------------------------------------------------------------

type refundInput struct {
	OrderItemID       *string `json:"orderItemId"`
	ExpectedPaymentID *string `json:"expectedPaymentId"`
	AmountMinor       *int64  `json:"amountMinor"`
	Reason            string  `json:"reason"`
}

type refundDTOEnvelope struct {
	Scope          scopeDTO  `json:"scope"`
	Refund         refundDTO `json:"refund"`
	OrderStatus    string    `json:"orderStatus"`
	RemainingMinor int64     `json:"remainingMinor"`
	Simulated      bool      `json:"simulated"`
}

// Refund refunds a whole order or one line. The server computes the amount.
func (h *Handler) Refund(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	orderID, ok := parseUUID(w, r, chi.URLParam(r, "orderId"), "orderId")
	if !ok {
		return
	}
	var in refundInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	cmd := commerceApp.RefundCommand{OrderID: orderID, AmountMinor: in.AmountMinor, Reason: in.Reason}
	if in.OrderItemID != nil {
		id, ok := parseUUID(w, r, *in.OrderItemID, "orderItemId")
		if !ok {
			return
		}
		cmd.OrderItemID = &id
	}
	if in.ExpectedPaymentID != nil {
		id, ok := parseUUID(w, r, *in.ExpectedPaymentID, "expectedPaymentId")
		if !ok {
			return
		}
		cmd.ExpectedPaymentID = &id
	}
	outcome, err := h.svc.Refund(r.Context(), actor, access, cmd)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	refund := outcome.Refund
	httpapi.WriteJSON(w, r, http.StatusCreated, refundDTOEnvelope{
		Scope: scopeOf(access),
		Refund: refundDTO{
			ID: refund.ID.String(), OrderID: refund.OrderID.String(), PaymentID: refund.PaymentID.String(),
			OrderItemID: uuidPtr(refund.OrderItemID), Status: refund.Status,
			AmountMinor: refund.AmountMinor, Currency: refund.Currency, Reason: refund.Reason,
			ProviderRefundID: refund.ProviderRefundID, CreatedAt: timeRFC3339(refund.CreatedAt),
			CompletedAt: timePtr(refund.CompletedAt),
		},
		OrderStatus: outcome.OrderStatus, RemainingMinor: outcome.RemainingMinor, Simulated: outcome.Simulated,
	})
}

type settlementsDTO struct {
	Scope       scopeDTO             `json:"scope"`
	Settlements []settlementDTO      `json:"settlements"`
	Summary     settlementSummaryDTO `json:"summary"`
}

// Settlements returns the tenant commerce ledger.
func (h *Handler) Settlements(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Settlements(r.Context(), actor, access, parseLimit(r))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := settlementsDTO{
		Scope:       scopeOf(access),
		Settlements: make([]settlementDTO, 0, len(view.Settlements)),
		Summary: settlementSummaryDTO{
			Currency: view.Summary.Currency, SaleMinor: view.Summary.SaleMinor,
			RefundMinor: view.Summary.RefundMinor, BalanceMinor: view.Summary.BalanceMinor,
			SettlementRows: view.Summary.SettlementRows,
		},
	}
	for _, s := range view.Settlements {
		out.Settlements = append(out.Settlements, settlementDTO{
			ID: s.ID.String(), OrderID: s.OrderID.String(), PaymentID: uuidPtr(s.PaymentID),
			RefundID: uuidPtr(s.RefundID), Kind: s.Kind, Reference: s.Reference,
			AmountMinor: s.AmountMinor, Currency: s.Currency, CreatedAt: timeRFC3339(s.CreatedAt),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

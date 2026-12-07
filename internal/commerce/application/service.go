package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/money"
)

// Service implements the WP07 commerce use cases. Business rules live in the
// domain package and here; handlers only decode input and map results.
type Service struct {
	repos     RepoFactory
	tx        Transactor
	clock     Clock
	gate      ModuleGate
	directory StorefrontDirectory
	provider  PaymentProvider
	grantor   EnrollmentGrantor
}

// NewService wires the commerce service. A nil provider, grantor or storefront
// directory fails the dependent use cases closed with CodeUnavailable; it never
// silently degrades to a demo provider.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate,
	directory StorefrontDirectory, provider PaymentProvider, grantor EnrollmentGrantor) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate,
		directory: directory, provider: provider, grantor: grantor}
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Now()
}

func tenantScope(actorID, tenantID uuid.UUID) db.Scope {
	return db.Scope{ActorID: actorID, TenantID: tenantID}
}

// publicScope carries only the resolved tenant. A public storefront or webhook
// has no actor; RLS still scopes every read and write by tenant.
func publicScope(tenantID uuid.UUID) db.Scope {
	return db.Scope{TenantID: tenantID}
}

func (s *Service) requireProvider() (PaymentProvider, error) {
	if s.provider == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the payment provider is not configured")
	}
	return s.provider, nil
}

func (s *Service) requireGrantor() (EnrollmentGrantor, error) {
	if s.grantor == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the enrollment grantor is not configured")
	}
	return s.grantor, nil
}

func (s *Service) requireDirectory() (StorefrontDirectory, error) {
	if s.directory == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the storefront directory is not configured")
	}
	return s.directory, nil
}

// ensureLearning enforces the existing module entitlement. A missing resolver
// fails closed rather than granting access.
func (s *Service) ensureLearning(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the entitlement resolver is not configured")
	}
	on, err := s.gate.LearningEnabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "the learning module is not enabled for this workspace")
	}
	return nil
}

func isNotFound(err error) bool {
	typed, ok := apperror.As(err)
	return ok && typed.Code == apperror.CodeNotFound
}

func isConflict(err error) bool {
	typed, ok := apperror.As(err)
	return ok && typed.Code == apperror.CodeConflict
}

// resolveStorefront resolves a public tenant slug for the storefront and the
// per-tenant provider webhook. No scope is set until the tenant is known.
func (s *Service) resolveStorefront(ctx context.Context, slug string) (StorefrontTenant, error) {
	directory, err := s.requireDirectory()
	if err != nil {
		return StorefrontTenant{}, err
	}
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return StorefrontTenant{}, apperror.New(apperror.CodeValidation, "tenant slug required")
	}
	tenant, err := directory.TenantBySlug(ctx, slug)
	if err != nil {
		return StorefrontTenant{}, err
	}
	if tenant.TenantID == uuid.Nil {
		return StorefrontTenant{}, apperror.New(apperror.CodeNotFound, "storefront not found")
	}
	return tenant, nil
}

// ---------------------------------------------------------------------------
// Storefront (public, active listings only)
// ---------------------------------------------------------------------------

// Storefront lists the public catalog of one tenant. It exposes only active
// products, their title/description and active price; no member data.
func (s *Service) Storefront(ctx context.Context, slug string) (StorefrontView, error) {
	tenant, err := s.resolveStorefront(ctx, slug)
	if err != nil {
		return StorefrontView{}, err
	}
	out := StorefrontView{Tenant: tenant}
	err = s.tx.Do(ctx, publicScope(tenant.TenantID), func(exec db.Executor) error {
		products, err := s.repos.For(exec).Products().List(ctx, tenant.TenantID, []string{domain.ProductActive})
		if err != nil {
			return err
		}
		out.Products = products
		return nil
	})
	if err != nil {
		return StorefrontView{}, err
	}
	return out, nil
}

// StorefrontProduct returns one public listing by slug. A draft or archived
// listing is not public even when its slug is known.
func (s *Service) StorefrontProduct(ctx context.Context, slug, productSlug string) (StorefrontView, error) {
	tenant, err := s.resolveStorefront(ctx, slug)
	if err != nil {
		return StorefrontView{}, err
	}
	out := StorefrontView{Tenant: tenant}
	err = s.tx.Do(ctx, publicScope(tenant.TenantID), func(exec db.Executor) error {
		product, err := s.repos.For(exec).Products().FindBySlug(ctx, tenant.TenantID, productSlug)
		if err != nil {
			return err
		}
		if product.Status != domain.ProductActive {
			return apperror.New(apperror.CodeNotFound, "storefront product not found")
		}
		out.Products = []domain.Product{*product}
		return nil
	})
	if err != nil {
		return StorefrontView{}, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Catalog administration
// ---------------------------------------------------------------------------

// ListProducts returns the staff catalog, including drafts and archived rows.
func (s *Service) ListProducts(ctx context.Context, actor authn.Actor, access WorkspaceAccess, statuses []string) ([]domain.Product, error) {
	if !domain.CanManageProducts(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "catalog administration requires an owner or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	for _, status := range statuses {
		if !domain.ValidProductStatus(status) {
			return nil, apperror.New(apperror.CodeValidation, "unknown product status filter")
		}
	}
	var out []domain.Product
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		products, err := s.repos.For(exec).Products().List(ctx, access.TenantID, statuses)
		if err != nil {
			return err
		}
		out = products
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateProduct creates a listing and its first price. The offering reference
// is not validated here: the learning module owns offering lifecycle and the
// enrollment grantor rejects an invalid offering at fulfilment.
func (s *Service) CreateProduct(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ProductInput) (*domain.Product, error) {
	if !domain.CanManageProducts(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "catalog administration requires an owner or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	product := &domain.Product{
		ID: uuid.New(), TenantID: access.TenantID, OfferingID: in.OfferingID,
		Slug: in.Slug, Title: in.Title, Description: in.Description, Status: in.Status,
		CreatedAt: now, UpdatedAt: now,
	}
	if product.Status == "" {
		product.Status = domain.ProductDraft
	}
	if err := domain.NormalizeProduct(product); err != nil {
		return nil, err
	}
	price, err := domain.NewPrice(in.PriceMinor, in.Currency)
	if err != nil {
		return nil, err
	}
	price.ID, price.TenantID, price.ProductID, price.CreatedAt = uuid.New(), access.TenantID, product.ID, now
	product.Price = &price
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if err := repos.Products().Insert(ctx, product); err != nil {
			return err
		}
		return repos.Products().ReplacePrice(ctx, access.TenantID, product.ID, &price)
	})
	if err != nil {
		return nil, err
	}
	return product, nil
}

// UpdateProduct edits mutable listing fields. A product's offering is immutable:
// moving historical orders to another offering would rewrite paid access.
func (s *Service) UpdateProduct(ctx context.Context, actor authn.Actor, access WorkspaceAccess, productID uuid.UUID, in ProductInput) (*domain.Product, error) {
	if !domain.CanManageProducts(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "catalog administration requires an owner or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	price, err := domain.NewPrice(in.PriceMinor, in.Currency)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var out *domain.Product
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		product, err := repos.Products().FindByID(ctx, access.TenantID, productID)
		if err != nil {
			return err
		}
		if in.OfferingID != uuid.Nil && in.OfferingID != product.OfferingID {
			return apperror.New(apperror.CodeConflict, "a product offering cannot change after it is created")
		}
		product.Slug, product.Title, product.Description = in.Slug, in.Title, in.Description
		if in.Status != "" {
			product.Status = in.Status
		}
		product.UpdatedAt = now
		if err := domain.NormalizeProduct(product); err != nil {
			return err
		}
		current, perr := repos.Products().ActivePrice(ctx, access.TenantID, productID)
		if perr != nil && !isNotFound(perr) {
			return perr
		}
		changed := current == nil || current.AmountMinor != price.AmountMinor || current.Currency != price.Currency
		if err := repos.Products().Update(ctx, product); err != nil {
			return err
		}
		if changed {
			price.ID, price.TenantID, price.ProductID, price.CreatedAt = uuid.New(), access.TenantID, product.ID, now
			if err := repos.Products().ReplacePrice(ctx, access.TenantID, product.ID, &price); err != nil {
				return err
			}
		}
		if current == nil || changed {
			product.Price = &price
		} else {
			product.Price = current
		}
		out = product
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Cart
// ---------------------------------------------------------------------------

// Cart returns the caller's open cart. A missing cart is an empty view; a GET
// never writes.
func (s *Service) Cart(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (CartView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CartView{}, err
	}
	var out CartView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		view, err := cartView(ctx, s.repos.For(exec), access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		out = view
		return nil
	})
	if err != nil {
		return CartView{}, err
	}
	return out, nil
}

// AddCartItem stores a product in the caller's cart. Adding the same product
// again sets the requested quantity instead of summing it, so a client retry is
// idempotent.
func (s *Service) AddCartItem(ctx context.Context, actor authn.Actor, access WorkspaceAccess, productID uuid.UUID, quantity int) (CartView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CartView{}, err
	}
	if !domain.ValidQuantity(quantity) {
		return CartView{}, apperror.New(apperror.CodeValidation, "quantity must be between 1 and 999")
	}
	now := s.now()
	var out CartView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		product, err := repos.Products().FindByID(ctx, access.TenantID, productID)
		if err != nil {
			return err
		}
		if product.Status != domain.ProductActive {
			return apperror.New(apperror.CodeConflict, "only an active product can be added to a cart")
		}
		price, err := repos.Products().ActivePrice(ctx, access.TenantID, productID)
		if err != nil {
			return err
		}
		cart, err := repos.Carts().OpenCart(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		if cart == nil {
			cart = &domain.Cart{
				ID: uuid.New(), TenantID: access.TenantID, UserID: actor.UserID,
				Status: domain.CartOpen, CreatedAt: now, UpdatedAt: now,
			}
			if err := repos.Carts().Insert(ctx, cart); err != nil {
				return err
			}
		}
		item := &domain.CartItem{
			ID: uuid.New(), TenantID: access.TenantID, CartID: cart.ID, ProductID: productID,
			OfferingID: product.OfferingID, Quantity: quantity,
			Title: product.Title, UnitAmountMinor: price.AmountMinor, Currency: price.Currency,
		}
		if err := repos.Carts().UpsertItem(ctx, access.TenantID, item); err != nil {
			return err
		}
		view, err := cartView(ctx, repos, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		out = view
		return nil
	})
	if err != nil {
		return CartView{}, err
	}
	return out, nil
}

// UpdateCartItem sets an item quantity.
func (s *Service) UpdateCartItem(ctx context.Context, actor authn.Actor, access WorkspaceAccess, itemID uuid.UUID, quantity int) (CartView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CartView{}, err
	}
	if !domain.ValidQuantity(quantity) {
		return CartView{}, apperror.New(apperror.CodeValidation, "quantity must be between 1 and 999")
	}
	now := s.now()
	var out CartView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		cart, err := repos.Carts().OpenCart(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		if cart == nil {
			return apperror.New(apperror.CodeNotFound, "cart not found")
		}
		if _, err := repos.Carts().Item(ctx, access.TenantID, cart.ID, itemID); err != nil {
			return err
		}
		if err := repos.Carts().UpdateQuantity(ctx, access.TenantID, cart.ID, itemID, quantity, now); err != nil {
			return err
		}
		view, err := cartView(ctx, repos, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		out = view
		return nil
	})
	if err != nil {
		return CartView{}, err
	}
	return out, nil
}

// RemoveCartItem removes one item from the caller's open cart.
func (s *Service) RemoveCartItem(ctx context.Context, actor authn.Actor, access WorkspaceAccess, itemID uuid.UUID) (CartView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CartView{}, err
	}
	var out CartView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		cart, err := repos.Carts().OpenCart(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		if cart == nil {
			return apperror.New(apperror.CodeNotFound, "cart not found")
		}
		if err := repos.Carts().DeleteItem(ctx, access.TenantID, cart.ID, itemID); err != nil {
			return err
		}
		view, err := cartView(ctx, repos, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		out = view
		return nil
	})
	if err != nil {
		return CartView{}, err
	}
	return out, nil
}

// cartView rebuilds the buyer's basket from current catalog rows. Amounts are
// computed with integer arithmetic; a mixed-currency basket is rejected.
func cartView(ctx context.Context, repos Repos, tenantID, userID uuid.UUID) (CartView, error) {
	cart, err := repos.Carts().OpenCart(ctx, tenantID, userID)
	if err != nil {
		return CartView{}, err
	}
	if cart == nil {
		return CartView{Items: []domain.CartItem{}}, nil
	}
	items, err := repos.Carts().Items(ctx, tenantID, cart.ID)
	if err != nil {
		return CartView{}, err
	}
	out := CartView{Cart: cart, Items: items, Currency: ""}
	for i := range items {
		item := &items[i]
		if out.Currency == "" {
			out.Currency = item.Currency
		} else if item.Currency != out.Currency {
			return CartView{}, apperror.New(apperror.CodeConflict, "the cart mixes currencies")
		}
		line, err := domain.LineAmount(item.UnitAmountMinor, item.Quantity)
		if err != nil {
			return CartView{}, err
		}
		item.LineAmountMinor = line
		out.SubtotalMinor += line
	}
	out.Items = items
	return out, nil
}

// ---------------------------------------------------------------------------
// Checkout and orders
// ---------------------------------------------------------------------------

// Checkout turns the open cart into an immutable order snapshot and a provider
// intent. Repeating the same idempotency key returns the existing order.
func (s *Service) Checkout(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CheckoutInput) (CheckoutResult, error) {
	if err := domain.ValidateIdempotencyKey(in.IdempotencyKey); err != nil {
		return CheckoutResult{}, err
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CheckoutResult{}, err
	}
	provider, err := s.requireProvider()
	if err != nil {
		return CheckoutResult{}, err
	}
	if _, err := s.requireGrantor(); err != nil {
		return CheckoutResult{}, err
	}
	key := strings.TrimSpace(in.IdempotencyKey)
	now := s.now()
	var out CheckoutResult
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		reused, ok, err := reuseCheckout(ctx, repos, provider, access.TenantID, actor.UserID, key, now)
		if err != nil {
			return err
		}
		if ok {
			out = reused
			return nil
		}
		cart, err := repos.Carts().OpenCartForUpdate(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		if cart == nil {
			return apperror.New(apperror.CodeConflict, "the cart is empty or already checked out")
		}
		items, err := repos.Carts().Items(ctx, access.TenantID, cart.ID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return apperror.New(apperror.CodeValidation, "the cart is empty")
		}
		order := &domain.Order{
			ID: uuid.New(), TenantID: access.TenantID, UserID: actor.UserID,
			Status: domain.OrderPending, IdempotencyKey: key,
			CreatedAt: now, UpdatedAt: now,
		}
		orderItems := make([]domain.OrderItem, 0, len(items))
		for _, item := range items {
			product, err := repos.Products().FindByID(ctx, access.TenantID, item.ProductID)
			if err != nil {
				if isNotFound(err) {
					return apperror.New(apperror.CodeConflict, "a product in the cart is no longer available")
				}
				return err
			}
			if product.Status != domain.ProductActive {
				return apperror.New(apperror.CodeConflict, "a product in the cart is no longer available")
			}
			price, err := repos.Products().ActivePrice(ctx, access.TenantID, item.ProductID)
			if err != nil {
				if isNotFound(err) {
					return apperror.New(apperror.CodeConflict, "a product in the cart has no active price")
				}
				return err
			}
			if order.Currency != "" && order.Currency != price.Currency {
				return apperror.New(apperror.CodeConflict, "the cart mixes currencies")
			}
			line, err := domain.LineAmount(price.AmountMinor, item.Quantity)
			if err != nil {
				return err
			}
			order.Currency = price.Currency
			orderItems = append(orderItems, domain.OrderItem{
				ID: uuid.New(), TenantID: access.TenantID, OrderID: order.ID,
				ProductID: product.ID, OfferingID: product.OfferingID, Title: product.Title,
				UnitAmountMinor: price.AmountMinor, Quantity: item.Quantity, LineAmountMinor: line,
			})
		}
		total, err := domain.OrderTotal(orderItems)
		if err != nil {
			return err
		}
		if total <= 0 {
			return apperror.New(apperror.CodeValidation, "a paid checkout needs a positive total")
		}
		if _, err := money.New(total, order.Currency); err != nil {
			return err
		}
		order.TotalMinor = total
		intent, err := provider.CreateIntent(ctx, IntentInput{
			TenantID: access.TenantID, OrderID: order.ID, AmountMinor: total,
			Currency: order.Currency, Reference: "order:" + order.ID.String(),
		})
		if err != nil {
			return err
		}
		if intent.IntentID == "" || intent.Provider == "" {
			return apperror.New(apperror.CodeUnavailable, "the payment provider returned an incomplete intent")
		}
		payment := &domain.Payment{
			ID: uuid.New(), TenantID: access.TenantID, OrderID: order.ID,
			Provider: intent.Provider, IntentID: intent.IntentID, Status: domain.PaymentPending,
			AmountMinor: total, Currency: order.Currency, CreatedAt: now, UpdatedAt: now,
		}
		if err := repos.Orders().Insert(ctx, order); err != nil {
			return err
		}
		for i := range orderItems {
			if err := repos.Orders().InsertItem(ctx, &orderItems[i]); err != nil {
				return err
			}
		}
		order.Items = orderItems
		if err := repos.Payments().Insert(ctx, payment); err != nil {
			return err
		}
		if err := repos.Carts().MarkConverted(ctx, access.TenantID, cart.ID, now); err != nil {
			return err
		}
		out = CheckoutResult{Order: order, Payment: payment, RedirectURL: intent.RedirectURL}
		return nil
	})
	if err != nil {
		// Two concurrent requests with the same key: the unique constraint picks
		// one winner, and the loser returns that same order.
		if isConflict(err) {
			if existing, ok := s.reuseCheckout(ctx, actor, access, provider, key); ok {
				return existing, nil
			}
		}
		return CheckoutResult{}, err
	}
	return out, nil
}

// reuseCheckout loads an existing order for the key and fills a missing intent.
// It is used both on the fast path and after a duplicate-key race.
func reuseCheckout(ctx context.Context, repos Repos, provider PaymentProvider, tenantID, userID uuid.UUID, key string, now time.Time) (CheckoutResult, bool, error) {
	order, err := repos.Orders().FindByIdempotency(ctx, tenantID, userID, key)
	if err != nil {
		return CheckoutResult{}, false, err
	}
	if order == nil {
		return CheckoutResult{}, false, nil
	}
	payment, err := repos.Payments().FindByOrder(ctx, tenantID, order.ID)
	if err != nil {
		return CheckoutResult{}, false, err
	}
	if payment == nil {
		return CheckoutResult{}, false, apperror.New(apperror.CodeInternal, "the order has no payment attempt")
	}
	out := CheckoutResult{Order: order, Payment: payment, Reused: true}
	if payment.IntentID != "" {
		return out, true, nil
	}
	intent, err := provider.CreateIntent(ctx, IntentInput{
		TenantID: tenantID, OrderID: order.ID, AmountMinor: order.TotalMinor,
		Currency: order.Currency, Reference: "order:" + order.ID.String(),
	})
	if err != nil {
		return CheckoutResult{}, false, err
	}
	if intent.IntentID == "" || intent.Provider == "" {
		return CheckoutResult{}, false, apperror.New(apperror.CodeUnavailable, "the payment provider returned an incomplete intent")
	}
	if err := repos.Payments().SetIntent(ctx, tenantID, payment.ID, intent.IntentID, now); err != nil {
		return CheckoutResult{}, false, err
	}
	payment.IntentID, payment.Provider, payment.UpdatedAt = intent.IntentID, intent.Provider, now
	out.RedirectURL = intent.RedirectURL
	return out, true, nil
}

func (s *Service) reuseCheckout(ctx context.Context, actor authn.Actor, access WorkspaceAccess, provider PaymentProvider, key string) (CheckoutResult, bool) {
	var out CheckoutResult
	var ok bool
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		var err error
		out, ok, err = reuseCheckout(ctx, s.repos.For(exec), provider, access.TenantID, actor.UserID, key, s.now())
		return err
	})
	if err != nil {
		return CheckoutResult{}, false
	}
	return out, ok
}

// Order returns one order to its buyer or to staff with order visibility.
func (s *Service) Order(ctx context.Context, actor authn.Actor, access WorkspaceAccess, orderID uuid.UUID) (OrderView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return OrderView{}, err
	}
	var out OrderView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		order, err := repos.Orders().Get(ctx, access.TenantID, orderID)
		if err != nil {
			return err
		}
		if order.UserID != actor.UserID && !domain.CanViewOrders(access.Role) {
			return apperror.New(apperror.CodeNotFound, "order not found")
		}
		items, err := repos.Orders().Items(ctx, access.TenantID, order.ID)
		if err != nil {
			return err
		}
		order.Items = items
		payment, err := repos.Payments().FindByOrder(ctx, access.TenantID, order.ID)
		if err != nil && !isNotFound(err) {
			return err
		}
		out = OrderView{Order: order, Payment: payment}
		return nil
	})
	if err != nil {
		return OrderView{}, err
	}
	return out, nil
}

// Orders lists the caller's orders, or the tenant's orders for staff. A staff
// user may filter by buyer; a buyer may not list another buyer.
func (s *Service) Orders(ctx context.Context, actor authn.Actor, access WorkspaceAccess, all bool, userID *uuid.UUID, limit int) ([]OrderView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	filter := &actor.UserID
	if all || userID != nil {
		if !domain.CanViewOrders(access.Role) {
			return nil, apperror.New(apperror.CodeDenied, "listing other buyers' orders requires a finance, administrator or owner grant")
		}
		filter = userID
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	var out []OrderView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		orders, err := repos.Orders().List(ctx, access.TenantID, filter, limit)
		if err != nil {
			return err
		}
		out = make([]OrderView, 0, len(orders))
		for i := range orders {
			items, err := repos.Orders().Items(ctx, access.TenantID, orders[i].ID)
			if err != nil {
				return err
			}
			orders[i].Items = items
			payment, err := repos.Payments().FindByOrder(ctx, access.TenantID, orders[i].ID)
			if err != nil && !isNotFound(err) {
				return err
			}
			out = append(out, OrderView{Order: &orders[i], Payment: payment})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Provider webhook
// ---------------------------------------------------------------------------

// Webhook verifies and applies one provider callback. The event is claimed by a
// unique (provider, event_id) row before any mutation, so a concurrent replay
// is a no-op.
func (s *Service) Webhook(ctx context.Context, slug, providerName string, headers map[string]string, body []byte) (WebhookResult, error) {
	provider, err := s.requireProvider()
	if err != nil {
		return WebhookResult{}, err
	}
	tenant, err := s.resolveStorefront(ctx, slug)
	if err != nil {
		return WebhookResult{}, err
	}
	event, err := provider.VerifyWebhook(ctx, headers, body)
	if err != nil {
		// The adapter maps a bad signature to CodeDenied. Anything else stays
		// typed so the handler can answer safely.
		return WebhookResult{}, err
	}
	if event.Provider == "" || event.EventID == "" || event.EventType == "" {
		return WebhookResult{}, apperror.New(apperror.CodeUnavailable, "the payment provider returned an incomplete event")
	}
	if providerName != "" && !strings.EqualFold(event.Provider, providerName) {
		return WebhookResult{}, apperror.New(apperror.CodeDenied, "the webhook does not belong to the configured provider")
	}
	now := s.now()
	var out WebhookResult
	err = s.tx.Do(ctx, publicScope(tenant.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		payment, order, resolveErr := resolveEventTarget(ctx, repos, tenant.TenantID, event)
		if resolveErr != nil {
			return resolveErr
		}
		record := &domain.PaymentEvent{
			ID: uuid.New(), TenantID: tenant.TenantID, Provider: event.Provider,
			EventID: event.EventID, EventType: event.EventType,
			Outcome: domain.OutcomeReceived, Payload: body, CreatedAt: now, ProcessedAt: &now,
		}
		if payment != nil {
			id := payment.ID
			record.PaymentID = &id
		}
		inserted, err := repos.Events().Insert(ctx, record)
		if err != nil {
			return err
		}
		if !inserted {
			// The unique (provider, event_id) pair is global, so a conflict can
			// belong to another tenant and stay invisible under this scope. Treat
			// that as an already-claimed delivery instead of an error.
			existing, err := repos.Events().Get(ctx, tenant.TenantID, event.Provider, event.EventID)
			if err != nil && !isNotFound(err) {
				return err
			}
			out = WebhookResult{Status: "duplicate", Duplicate: true}
			if existing != nil {
				out.Outcome = existing.Outcome
			}
			if order != nil {
				id := order.ID
				out.OrderID = &id
			}
			return nil
		}
		switch event.EventType {
		case domain.EventPaymentSucceeded:
			out, err = s.applyPaidEvent(ctx, repos, tenant.TenantID, record, event, payment, order, now)
			return err
		case domain.EventPaymentFailed:
			out, err = s.applyFailedEvent(ctx, repos, tenant.TenantID, record, payment, order, now)
			return err
		default:
			if err := repos.Events().MarkOutcome(ctx, tenant.TenantID, record.ID, domain.OutcomeIgnored, now); err != nil {
				return err
			}
			out = WebhookResult{Status: "ignored", Outcome: domain.OutcomeIgnored}
			if order != nil {
				id := order.ID
				out.OrderID = &id
			}
			return nil
		}
	})
	if err != nil {
		return WebhookResult{}, err
	}
	return out, nil
}

// resolveEventTarget finds the intent's payment and order inside the tenant
// scope. A missing target is not an error here: the event is still recorded and
// reported as rejected.
func resolveEventTarget(ctx context.Context, repos Repos, tenantID uuid.UUID, event WebhookEvent) (*domain.Payment, *domain.Order, error) {
	var payment *domain.Payment
	var err error
	if event.IntentID != "" {
		payment, err = repos.Payments().FindByIntent(ctx, tenantID, event.Provider, event.IntentID)
		if err != nil && !isNotFound(err) {
			return nil, nil, err
		}
	}
	if payment == nil && event.OrderID != "" {
		orderID, perr := uuid.Parse(event.OrderID)
		if perr == nil {
			payment, err = repos.Payments().FindByOrder(ctx, tenantID, orderID)
			if err != nil && !isNotFound(err) {
				return nil, nil, err
			}
		}
	}
	if payment == nil {
		return nil, nil, nil
	}
	order, err := repos.Orders().GetForUpdate(ctx, tenantID, payment.OrderID)
	if err != nil {
		if isNotFound(err) {
			return payment, nil, nil
		}
		return nil, nil, err
	}
	return payment, order, nil
}

func (s *Service) applyPaidEvent(ctx context.Context, repos Repos, tenantID uuid.UUID, record *domain.PaymentEvent, event WebhookEvent, payment *domain.Payment, order *domain.Order, now time.Time) (WebhookResult, error) {
	reject := func(status string) (WebhookResult, error) {
		if err := repos.Events().MarkOutcome(ctx, tenantID, record.ID, domain.OutcomeRejected, now); err != nil {
			return WebhookResult{}, err
		}
		out := WebhookResult{Status: status, Outcome: domain.OutcomeRejected}
		if order != nil {
			id := order.ID
			out.OrderID = &id
		}
		return out, nil
	}
	if payment == nil || order == nil {
		return reject("rejected")
	}
	if !strings.EqualFold(payment.Provider, event.Provider) {
		return reject("rejected")
	}
	if event.AmountMinor != order.TotalMinor || !strings.EqualFold(event.Currency, order.Currency) {
		return reject("rejected")
	}
	switch order.Status {
	case domain.OrderCanceled:
		return reject("canceled")
	case domain.OrderPaid, domain.OrderFulfilled, domain.OrderPartiallyRefunded, domain.OrderRefunded:
		if err := repos.Events().MarkOutcome(ctx, tenantID, record.ID, domain.OutcomeIgnored, now); err != nil {
			return WebhookResult{}, err
		}
		return WebhookResult{Status: order.Status, Outcome: domain.OutcomeIgnored, OrderID: ptrUUID(order.ID)}, nil
	}
	if order.Status != domain.OrderPending {
		return reject("rejected")
	}
	grantor, err := s.requireGrantor()
	if err != nil {
		return WebhookResult{}, err
	}
	if err := domain.ValidateTransition(domain.OrderPending, domain.OrderPaid); err != nil {
		return WebhookResult{}, err
	}
	if err := repos.Payments().MarkStatus(ctx, tenantID, payment.ID, domain.PaymentPending, domain.PaymentSucceeded, now); err != nil {
		return WebhookResult{}, err
	}
	if err := repos.Orders().MarkPaid(ctx, tenantID, order.ID, now); err != nil {
		return WebhookResult{}, err
	}
	items, err := repos.Orders().Items(ctx, tenantID, order.ID)
	if err != nil {
		return WebhookResult{}, err
	}
	if len(items) == 0 {
		return WebhookResult{}, apperror.New(apperror.CodeConflict, "the paid order has no items to fulfil")
	}
	for _, item := range items {
		if err := grantor.GrantPaidAccess(ctx, tenantID, item.OfferingID, order.UserID, order.ID); err != nil {
			return WebhookResult{}, err
		}
	}
	if _, err := repos.Settlements().Insert(ctx, &domain.Settlement{
		ID: uuid.New(), TenantID: tenantID, OrderID: order.ID, PaymentID: ptrUUID(payment.ID),
		Kind: domain.SettlementSale, Reference: "sale:" + order.ID.String(),
		AmountMinor: order.TotalMinor, Currency: order.Currency, CreatedAt: now,
	}); err != nil {
		return WebhookResult{}, err
	}
	if err := domain.ValidateTransition(domain.OrderPaid, domain.OrderFulfilled); err != nil {
		return WebhookResult{}, err
	}
	if err := repos.Orders().MarkFulfilled(ctx, tenantID, order.ID, now); err != nil {
		return WebhookResult{}, err
	}
	if err := repos.Events().MarkOutcome(ctx, tenantID, record.ID, domain.OutcomeProcessed, now); err != nil {
		return WebhookResult{}, err
	}
	return WebhookResult{Status: domain.OrderFulfilled, Outcome: domain.OutcomeProcessed, OrderID: ptrUUID(order.ID)}, nil
}

func (s *Service) applyFailedEvent(ctx context.Context, repos Repos, tenantID uuid.UUID, record *domain.PaymentEvent, payment *domain.Payment, order *domain.Order, now time.Time) (WebhookResult, error) {
	if payment == nil || order == nil {
		if err := repos.Events().MarkOutcome(ctx, tenantID, record.ID, domain.OutcomeRejected, now); err != nil {
			return WebhookResult{}, err
		}
		return WebhookResult{Status: "rejected", Outcome: domain.OutcomeRejected}, nil
	}
	// A failure never regresses a paid order. Late failure notices are recorded
	// for reconciliation and ignored.
	if order.Status != domain.OrderPending {
		if err := repos.Events().MarkOutcome(ctx, tenantID, record.ID, domain.OutcomeIgnored, now); err != nil {
			return WebhookResult{}, err
		}
		return WebhookResult{Status: order.Status, Outcome: domain.OutcomeIgnored, OrderID: ptrUUID(order.ID)}, nil
	}
	if err := repos.Payments().MarkStatus(ctx, tenantID, payment.ID, domain.PaymentPending, domain.PaymentFailed, now); err != nil {
		return WebhookResult{}, err
	}
	if err := repos.Orders().Cancel(ctx, tenantID, order.ID, now); err != nil {
		return WebhookResult{}, err
	}
	if err := repos.Events().MarkOutcome(ctx, tenantID, record.ID, domain.OutcomeProcessed, now); err != nil {
		return WebhookResult{}, err
	}
	return WebhookResult{Status: domain.OrderCanceled, Outcome: domain.OutcomeProcessed, OrderID: ptrUUID(order.ID)}, nil
}

// ---------------------------------------------------------------------------
// Refunds and tenant settlement
// ---------------------------------------------------------------------------

// Refund refunds a whole order or one line. Amounts are computed from stored
// order rows; a client cannot choose an arbitrary amount.
func (s *Service) Refund(ctx context.Context, actor authn.Actor, access WorkspaceAccess, cmd RefundCommand) (RefundOutcome, error) {
	if !domain.CanRefund(access.Role) {
		return RefundOutcome{}, apperror.New(apperror.CodeDenied, "refunds require an owner or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return RefundOutcome{}, err
	}
	provider, err := s.requireProvider()
	if err != nil {
		return RefundOutcome{}, err
	}
	grantor, err := s.requireGrantor()
	if err != nil {
		return RefundOutcome{}, err
	}
	reason, err := domain.ValidateReason(cmd.Reason)
	if err != nil {
		return RefundOutcome{}, err
	}
	now := s.now()
	var out RefundOutcome
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		order, err := repos.Orders().GetForUpdate(ctx, access.TenantID, cmd.OrderID)
		if err != nil {
			return err
		}
		switch order.Status {
		case domain.OrderPaid, domain.OrderFulfilled, domain.OrderPartiallyRefunded:
		default:
			return apperror.New(apperror.CodeConflict, "only a paid order can be refunded")
		}
		items, err := repos.Orders().Items(ctx, access.TenantID, order.ID)
		if err != nil {
			return err
		}
		refunded, err := repos.Refunds().Total(ctx, access.TenantID, order.ID)
		if err != nil {
			return err
		}
		remaining := domain.RemainingRefundable(order.TotalMinor, refunded)
		if remaining <= 0 {
			return apperror.New(apperror.CodeConflict, "the order is already fully refunded")
		}
		payment, err := repos.Payments().FindByOrder(ctx, access.TenantID, order.ID)
		if err != nil {
			return err
		}
		switch payment.Status {
		case domain.PaymentSucceeded, domain.PaymentPartiallyRefunded:
		default:
			return apperror.New(apperror.CodeConflict, "the order payment is not refundable")
		}
		var amount int64
		var affected []domain.OrderItem
		if cmd.OrderItemID != nil {
			item, found := findItem(items, *cmd.OrderItemID)
			if !found {
				return apperror.New(apperror.CodeNotFound, "order item not found")
			}
			if existing, err := repos.Refunds().ForItem(ctx, access.TenantID, order.ID, item.ID); err != nil {
				return err
			} else if existing != nil {
				return apperror.New(apperror.CodeConflict, "the order line is already refunded")
			}
			amount = item.LineAmountMinor
			if cmd.AmountMinor != nil && *cmd.AmountMinor != amount {
				return apperror.New(apperror.CodeConflict, "the line refund amount is computed by the server")
			}
			affected = []domain.OrderItem{item}
		} else {
			amount = remaining
			if cmd.AmountMinor != nil && *cmd.AmountMinor != amount {
				return apperror.New(apperror.CodeConflict, "the order refund amount is computed by the server")
			}
			affected = items
		}
		if err := domain.ValidateRefund(order.TotalMinor, refunded, amount); err != nil {
			return err
		}
		if _, err := money.New(amount, order.Currency); err != nil {
			return err
		}
		result, err := provider.Refund(ctx, RefundInput{
			TenantID: access.TenantID, OrderID: order.ID, IntentID: payment.IntentID,
			AmountMinor: amount, Currency: order.Currency, Reason: reason,
			IdempotencyKey: "refund:" + order.ID.String() + ":" + refundSubject(cmd.OrderItemID),
		})
		if err != nil {
			return err
		}
		if result.Status != domain.RefundSucceeded {
			return apperror.New(apperror.CodeUnavailable, "the payment provider did not confirm the refund")
		}
		refund := &domain.Refund{
			ID: uuid.New(), TenantID: access.TenantID, OrderID: order.ID, PaymentID: payment.ID,
			OrderItemID: cmd.OrderItemID, Status: domain.RefundSucceeded,
			AmountMinor: amount, Currency: order.Currency, Reason: reason,
			ProviderRefundID: result.ProviderRefundID, CreatedBy: ptrUUID(actor.UserID),
			CreatedAt: now, UpdatedAt: now, CompletedAt: &now,
		}
		if err := repos.Refunds().Insert(ctx, refund); err != nil {
			return err
		}
		totalRefunded := refunded + amount
		orderStatus := domain.StatusAfterRefund(order.TotalMinor, totalRefunded)
		if err := repos.Orders().SetRefundStatus(ctx, access.TenantID, order.ID, orderStatus, now); err != nil {
			return err
		}
		paymentStatus := domain.PaymentStatusAfterRefund(order.TotalMinor, totalRefunded)
		if err := repos.Payments().MarkStatus(ctx, access.TenantID, payment.ID, payment.Status, paymentStatus, now); err != nil {
			return err
		}
		if _, err := repos.Settlements().Insert(ctx, &domain.Settlement{
			ID: uuid.New(), TenantID: access.TenantID, OrderID: order.ID, PaymentID: ptrUUID(payment.ID),
			RefundID: ptrUUID(refund.ID), Kind: domain.SettlementRefund,
			Reference: "refund:" + refund.ID.String(), AmountMinor: -amount,
			Currency: order.Currency, CreatedAt: now,
		}); err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, item := range affected {
			if seen[item.OfferingID] {
				continue
			}
			seen[item.OfferingID] = true
			if err := grantor.RevokePaidAccess(ctx, access.TenantID, item.OfferingID, order.UserID, order.ID, reason); err != nil {
				return err
			}
		}
		out = RefundOutcome{
			Refund: refund, OrderStatus: orderStatus,
			RemainingMinor: domain.RemainingRefundable(order.TotalMinor, totalRefunded),
		}
		return nil
	})
	if err != nil {
		return RefundOutcome{}, err
	}
	return out, nil
}

func findItem(items []domain.OrderItem, id uuid.UUID) (domain.OrderItem, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return domain.OrderItem{}, false
}

func refundSubject(itemID *uuid.UUID) string {
	if itemID == nil {
		return "full"
	}
	return itemID.String()
}

// Settlements returns the tenant commerce ledger. This ledger is separate from
// the WP02 SaaS subscription ledger and never mixes with it.
func (s *Service) Settlements(ctx context.Context, actor authn.Actor, access WorkspaceAccess, limit int) (SettlementsView, error) {
	if !domain.CanRefund(access.Role) {
		return SettlementsView{}, apperror.New(apperror.CodeDenied, "the settlement ledger requires an owner or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return SettlementsView{}, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var out SettlementsView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Settlements().List(ctx, access.TenantID, limit)
		if err != nil {
			return err
		}
		out.Settlements = rows
		out.Summary.SettlementRows = len(rows)
		for _, row := range rows {
			if out.Summary.Currency == "" {
				out.Summary.Currency = row.Currency
			}
			if row.Kind == domain.SettlementRefund {
				out.Summary.RefundMinor += -row.AmountMinor
			} else {
				out.Summary.SaleMinor += row.AmountMinor
			}
		}
		out.Summary.BalanceMinor = out.Summary.SaleMinor - out.Summary.RefundMinor
		return nil
	})
	if err != nil {
		return SettlementsView{}, err
	}
	return out, nil
}

func ptrUUID(value uuid.UUID) *uuid.UUID { return &value }

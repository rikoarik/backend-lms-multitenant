package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/money"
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
		cart, err := repos.Carts().OpenCartForUpdate(ctx, access.TenantID, actor.UserID)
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
		cart, err := repos.Carts().OpenCartForUpdate(ctx, access.TenantID, actor.UserID)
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
		cart, err := repos.Carts().OpenCartForUpdate(ctx, access.TenantID, actor.UserID)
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

// cartView prices the cart from one catalog snapshot. An unavailable line keeps
// the basket visible but prevents issuing a checkout precondition.
func cartView(ctx context.Context, repos Repos, tenantID, userID uuid.UUID) (CartView, error) {
	cart, err := repos.Carts().OpenCart(ctx, tenantID, userID)
	if err != nil {
		return CartView{}, err
	}
	if cart == nil {
		return CartView{Items: []domain.CartItem{}}, nil
	}
	return priceCart(ctx, repos.Carts(), cart)
}

func priceCart(ctx context.Context, repo CartRepo, cart *domain.Cart) (CartView, error) {
	items, err := repo.Items(ctx, cart.TenantID, cart.ID)
	if err != nil {
		return CartView{}, err
	}
	out := CartView{Cart: cart, Items: items}
	available := len(items) > 0
	for i := range items {
		item := &items[i]
		if item.ProductStatus != domain.ProductActive || item.PriceID == uuid.Nil {
			available = false
		}
		if item.Currency == "" {
			continue
		}
		if out.Currency == "" {
			out.Currency = item.Currency
		} else if item.Currency != out.Currency {
			return CartView{}, apperror.New(apperror.CodeConflict, "the cart mixes currencies")
		}
		line, err := domain.LineAmount(item.UnitAmountMinor, item.Quantity)
		if err != nil {
			return CartView{}, err
		}
		if out.SubtotalMinor > math.MaxInt64-line {
			return CartView{}, apperror.New(apperror.CodeValidation, "order total overflows")
		}
		item.LineAmountMinor = line
		out.SubtotalMinor += line
	}
	if available && out.SubtotalMinor > 0 {
		out.Revision, err = cartRevision(cart, items)
	}
	return out, err
}

func cartRevision(cart *domain.Cart, items []domain.CartItem) (string, error) {
	// Use the exact priced lines, independent of repository row order. The
	// revision is a precondition, not a credential or a time-limited quote.
	ordered := append([]domain.CartItem(nil), items...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID.String() < ordered[j].ID.String() })
	data, err := json.Marshal(struct {
		Version string
		Cart    uuid.UUID
		Tenant  uuid.UUID
		Buyer   uuid.UUID
		Lines   []domain.CartItem
	}{"v1", cart.ID, cart.TenantID, cart.UserID, ordered})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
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
	revision, err := hex.DecodeString(in.CartRevision)
	if err != nil || len(revision) != sha256.Size || in.CartRevision != strings.ToLower(in.CartRevision) {
		return CheckoutResult{}, apperror.New(apperror.CodeValidation, "a valid cartRevision is required")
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
		reused, ok, err := reuseCheckout(ctx, repos, access.TenantID, actor.UserID, key, in.CartRevision)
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
			return apperror.New(apperror.CodeConflict, "the cart changed; reload it before checking out")
		}
		view, err := priceCart(ctx, repos.Carts(), cart)
		if err != nil {
			return err
		}
		if len(view.Items) == 0 {
			return apperror.New(apperror.CodeValidation, "the cart is empty")
		}
		if view.Revision == "" {
			return apperror.New(apperror.CodeConflict, "a cart line is no longer for sale; reload the cart")
		}
		if view.Revision != in.CartRevision {
			return apperror.New(apperror.CodeConflict, "the cart changed; reload it before checking out")
		}
		total := view.SubtotalMinor
		if total <= 0 {
			return apperror.New(apperror.CodeValidation, "a paid checkout needs a positive total")
		}
		if _, err := money.New(total, view.Currency); err != nil {
			return err
		}
		order := &domain.Order{
			ID: uuid.New(), TenantID: access.TenantID, UserID: actor.UserID,
			Status: domain.OrderPending, IdempotencyKey: key, CartRevision: view.Revision,
			Currency: view.Currency, TotalMinor: total, CreatedAt: now, UpdatedAt: now,
		}
		orderItems := make([]domain.OrderItem, 0, len(view.Items))
		for _, item := range view.Items {
			orderItems = append(orderItems, domain.OrderItem{
				ID: uuid.New(), TenantID: access.TenantID, OrderID: order.ID,
				ProductID: item.ProductID, OfferingID: item.OfferingID, Title: item.Title,
				UnitAmountMinor: item.UnitAmountMinor, Quantity: item.Quantity, LineAmountMinor: item.LineAmountMinor,
			})
		}
		// Claim the key before any provider call, including when a same-key
		// request locks a different cart after the original one converts.
		if err := repos.Orders().Insert(ctx, order); err != nil {
			return err
		}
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
			var reused CheckoutResult
			var ok bool
			retryErr := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
				var lookupErr error
				reused, ok, lookupErr = reuseCheckout(ctx, s.repos.For(exec), access.TenantID, actor.UserID, key, in.CartRevision)
				return lookupErr
			})
			if retryErr != nil {
				return CheckoutResult{}, retryErr
			}
			if ok {
				return reused, nil
			}
		}
		return CheckoutResult{}, err
	}
	return out, nil
}

// reuseCheckout only reports stored state. It never creates another intent.
func reuseCheckout(ctx context.Context, repos Repos, tenantID, userID uuid.UUID, key, revision string) (CheckoutResult, bool, error) {
	order, err := repos.Orders().FindByIdempotency(ctx, tenantID, userID, key)
	if err != nil {
		return CheckoutResult{}, false, err
	}
	if order == nil {
		return CheckoutResult{}, false, nil
	}
	if order.CartRevision != revision {
		return CheckoutResult{}, false, apperror.New(apperror.CodeConflict, "the checkout key belongs to a different cart revision")
	}
	payment, err := repos.Payments().FindByOrder(ctx, tenantID, order.ID)
	if err != nil {
		return CheckoutResult{}, false, err
	}
	if payment == nil || payment.IntentID == "" {
		return CheckoutResult{}, false, apperror.New(apperror.CodeUnavailable, "the stored payment attempt requires reconciliation")
	}
	return CheckoutResult{Order: order, Payment: payment, Reused: true}, true, nil
}

// Order returns an order to its buyer or to staff, with a quote for eligible owner/admin reads.
func (s *Service) Order(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, orderID uuid.UUID,
) (OrderView, error) {
	return s.readOrder(ctx, actor, access, orderID, domain.CanRefund(access.Role))
}

// CheckoutOrder uses the same visibility rules without exposing refund details.
func (s *Service) CheckoutOrder(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, orderID uuid.UUID,
) (OrderView, error) {
	return s.readOrder(ctx, actor, access, orderID, false)
}

func (s *Service) readOrder(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, orderID uuid.UUID, includeQuote bool,
) (OrderView, error) {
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
		out, err = orderView(ctx, repos, access.TenantID, order, includeQuote)
		return err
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
		includeQuote := domain.CanRefund(access.Role)
		for i := range orders {
			view, err := orderView(ctx, repos, access.TenantID, &orders[i], includeQuote)
			if err != nil {
				return err
			}
			out = append(out, view)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func orderView(
	ctx context.Context, repos Repos, tenantID uuid.UUID, order *domain.Order, includeQuote bool,
) (OrderView, error) {
	items, err := repos.Orders().Items(ctx, tenantID, order.ID)
	if err != nil {
		return OrderView{}, err
	}
	order.Items = items
	payment, err := repos.Payments().FindByOrder(ctx, tenantID, order.ID)
	if err != nil && !isNotFound(err) {
		return OrderView{}, err
	}
	view := OrderView{Order: order, Payment: payment}
	if !includeQuote || !domain.IsRefundableOrderStatus(order.Status) || payment == nil ||
		!domain.IsRefundablePaymentStatus(payment.Status) ||
		order.Currency != "IDR" || payment.Currency != order.Currency {
		return view, nil
	}
	refunded, err := repos.Refunds().Total(ctx, tenantID, order.ID)
	if err != nil {
		return OrderView{}, err
	}
	if remaining := domain.RemainingRefundable(order.TotalMinor, refunded); remaining > 0 {
		view.RefundQuote = &RefundQuote{
			PaymentID: payment.ID, AmountMinor: remaining, Currency: order.Currency,
			Simulated: payment.Provider == domain.LocalStubProvider,
		}
	}
	return view, nil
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
	if providerName != "" && event.Provider != providerName {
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
		// An intent may not yet be committed, or this may be the wrong tenant.
		// Do not consume the globally unique event ID until its target resolves.
		if event.IntentID != "" && (payment == nil || order == nil) {
			return apperror.New(apperror.CodeUnavailable, "the payment event target is not yet available")
		}
		if event.IntentID == "" {
			out = WebhookResult{Status: "ignored", Outcome: domain.OutcomeIgnored}
			if event.EventType == domain.EventPaymentSucceeded || event.EventType == domain.EventPaymentFailed {
				out = WebhookResult{Status: "rejected", Outcome: domain.OutcomeRejected}
			}
			return nil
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
		if (event.EventType == domain.EventPaymentSucceeded || event.EventType == domain.EventPaymentFailed) && !eventMatchesPayment(tenant.TenantID, event, payment, order) {
			if err := repos.Events().MarkOutcome(ctx, tenant.TenantID, record.ID, domain.OutcomeRejected, now); err != nil {
				return err
			}
			out = WebhookResult{Status: "rejected", Outcome: domain.OutcomeRejected}
			return nil
		}
		switch event.EventType {
		case domain.EventPaymentSucceeded:
			out, err = s.applyPaidEvent(ctx, exec, repos, tenant.TenantID, record, event, payment, order, now)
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
// scope. The caller handles missing targets without claiming an event ID.
func resolveEventTarget(ctx context.Context, repos Repos, tenantID uuid.UUID, event WebhookEvent) (*domain.Payment, *domain.Order, error) {
	var payment *domain.Payment
	var err error
	if event.IntentID != "" {
		payment, err = repos.Payments().FindByIntent(ctx, tenantID, event.Provider, event.IntentID)
		if err != nil && !isNotFound(err) {
			return nil, nil, err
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

// eventMatchesPayment requires every supplied reference to identify the same
// tenant-scoped payment. An order alone does not identify a payment attempt.
func eventMatchesPayment(tenantID uuid.UUID, event WebhookEvent, payment *domain.Payment, order *domain.Order) bool {
	if payment == nil || order == nil || payment.TenantID != tenantID || order.TenantID != tenantID || payment.OrderID != order.ID || payment.Provider != event.Provider {
		return false
	}
	if event.IntentID == "" || payment.IntentID == "" || event.IntentID != payment.IntentID {
		return false
	}
	if event.OrderID != "" {
		id, err := uuid.Parse(event.OrderID)
		if err != nil || id != order.ID {
			return false
		}
	}
	return true
}

func (s *Service) applyPaidEvent(ctx context.Context, exec db.Executor, repos Repos, tenantID uuid.UUID, record *domain.PaymentEvent, event WebhookEvent, payment *domain.Payment, order *domain.Order, now time.Time) (WebhookResult, error) {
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
	if payment.Provider != event.Provider {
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
	for _, offeringID := range orderedOfferingIDs(items) {
		if err := grantor.GrantPaidAccess(ctx, exec, tenantID, offeringID, order.UserID, order.ID); err != nil {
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
		if !domain.IsRefundableOrderStatus(order.Status) {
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
		if err != nil && !isNotFound(err) {
			return err
		}
		if payment == nil {
			return apperror.New(apperror.CodeConflict, "the order has no payment to refund")
		}
		if cmd.ExpectedPaymentID != nil && *cmd.ExpectedPaymentID != payment.ID {
			return apperror.New(apperror.CodeConflict, "the order payment changed; refresh the refund quote")
		}
		if !domain.IsRefundablePaymentStatus(payment.Status) {
			return apperror.New(apperror.CodeConflict, "the order payment is not refundable")
		}
		if payment.Currency != order.Currency {
			return apperror.New(apperror.CodeConflict, "the order payment currency does not match the order")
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
		providerName, simulated := provider.RefundProvider()
		if providerName == "" || providerName != payment.Provider {
			return apperror.New(apperror.CodeUnavailable, "the refund provider for this payment is not available")
		}
		result, err := provider.Refund(ctx, RefundInput{
			TenantID: access.TenantID, OrderID: order.ID, IntentID: payment.IntentID,
			AmountMinor: amount, Currency: order.Currency, Reason: reason,
			IdempotencyKey: "refund:" + order.ID.String() + ":" + refundSubject(cmd.OrderItemID),
		})
		if err != nil {
			return err
		}
		if result.Status != domain.RefundSucceeded || strings.TrimSpace(result.ProviderRefundID) == "" {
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
		for _, offeringID := range orderedOfferingIDs(affected) {
			if err := grantor.RevokePaidAccess(ctx, exec, access.TenantID, offeringID, order.UserID, order.ID, reason); err != nil {
				return err
			}
		}
		out = RefundOutcome{
			Refund: refund, OrderStatus: orderStatus,
			RemainingMinor: domain.RemainingRefundable(order.TotalMinor, totalRefunded), Simulated: simulated,
		}
		return nil
	})
	if err != nil {
		return RefundOutcome{}, err
	}
	return out, nil
}

// Commerce locks the order first, then learning offerings in UUID order. All
// multi-offering paths must keep this order to avoid cross-order deadlocks.
func orderedOfferingIDs(items []domain.OrderItem) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(items))
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		if !seen[item.OfferingID] {
			seen[item.OfferingID] = true
			ids = append(ids, item.OfferingID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids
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

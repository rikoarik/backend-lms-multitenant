// Package postgres provides pgx implementations for the WP07 commerce module.
// Every read and write runs inside the caller's tenant-scoped transaction so RLS
// applies. The repositories never touch another module's tables.
package postgres

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	commerceDomain "github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) commerceApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Products() commerceApp.ProductRepo       { return &ProductRepo{exec: r.exec} }
func (r *repos) Carts() commerceApp.CartRepo             { return &CartRepo{exec: r.exec} }
func (r *repos) Orders() commerceApp.OrderRepo           { return &OrderRepo{exec: r.exec} }
func (r *repos) Payments() commerceApp.PaymentRepo       { return &PaymentRepo{exec: r.exec} }
func (r *repos) Events() commerceApp.PaymentEventRepo    { return &PaymentEventRepo{exec: r.exec} }
func (r *repos) Refunds() commerceApp.RefundRepo         { return &RefundRepo{exec: r.exec} }
func (r *repos) Settlements() commerceApp.SettlementRepo { return &SettlementRepo{exec: r.exec} }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// ---------------------------------------------------------------------------
// Products
// ---------------------------------------------------------------------------

// ProductRepo persists catalog listings and their active price.
type ProductRepo struct{ exec db.Executor }

const productSelect = `SELECT p.id, p.tenant_id, p.offering_id, p.slug, p.title, p.description,
	p.status, p.created_at, p.updated_at,
	pr.id, pr.amount_minor, pr.currency
FROM commerce_products p
LEFT JOIN commerce_prices pr
  ON pr.tenant_id = p.tenant_id AND pr.product_id = p.id AND pr.active`

func scanProduct(row pgx.Row) (*commerceDomain.Product, error) {
	var p commerceDomain.Product
	var priceID *uuid.UUID
	var amount *int64
	var currency *string
	if err := row.Scan(&p.ID, &p.TenantID, &p.OfferingID, &p.Slug, &p.Title, &p.Description,
		&p.Status, &p.CreatedAt, &p.UpdatedAt, &priceID, &amount, &currency); err != nil {
		return nil, err
	}
	if priceID != nil && amount != nil && currency != nil {
		p.Price = &commerceDomain.Price{
			ID: *priceID, TenantID: p.TenantID, ProductID: p.ID,
			AmountMinor: *amount, Currency: *currency, Active: true,
		}
	}
	return &p, nil
}

// List returns catalog rows, optionally filtered by status.
func (r *ProductRepo) List(ctx context.Context, tenantID uuid.UUID, statuses []string) ([]commerceDomain.Product, error) {
	query := productSelect + ` WHERE p.tenant_id = $1`
	args := []any{tenantID}
	if len(statuses) > 0 {
		query += ` AND p.status = ANY($2)`
		args = append(args, statuses)
	}
	query += ` ORDER BY p.created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "products not found")
	}
	defer rows.Close()
	out := make([]commerceDomain.Product, 0)
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, db.MapError(err, "product row")
		}
		out = append(out, *p)
	}
	return out, db.MapError(rows.Err(), "products")
}

// FindBySlug returns one product by public slug.
func (r *ProductRepo) FindBySlug(ctx context.Context, tenantID uuid.UUID, slug string) (*commerceDomain.Product, error) {
	row := r.exec.QueryRow(ctx, productSelect+` WHERE p.tenant_id = $1 AND p.slug = $2`, tenantID, slug)
	p, err := scanProduct(row)
	if err != nil {
		return nil, db.MapError(err, "product not found")
	}
	return p, nil
}

// FindByID returns one product by id.
func (r *ProductRepo) FindByID(ctx context.Context, tenantID, id uuid.UUID) (*commerceDomain.Product, error) {
	row := r.exec.QueryRow(ctx, productSelect+` WHERE p.tenant_id = $1 AND p.id = $2`, tenantID, id)
	p, err := scanProduct(row)
	if err != nil {
		return nil, db.MapError(err, "product not found")
	}
	return p, nil
}

// Insert stores a listing. The active price is written separately.
func (r *ProductRepo) Insert(ctx context.Context, p *commerceDomain.Product) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO commerce_products
		(id, tenant_id, offering_id, slug, title, description, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.TenantID, p.OfferingID, p.Slug, p.Title, p.Description, p.Status, p.CreatedAt, p.UpdatedAt)
	return db.MapError(err, "product not found")
}

// Update edits mutable listing fields.
func (r *ProductRepo) Update(ctx context.Context, p *commerceDomain.Product) error {
	tag, err := r.exec.Exec(ctx, `UPDATE commerce_products
		SET slug = $3, title = $4, description = $5, status = $6, updated_at = $7
		WHERE tenant_id = $1 AND id = $2`,
		p.TenantID, p.ID, p.Slug, p.Title, p.Description, p.Status, p.UpdatedAt)
	if err != nil {
		return db.MapError(err, "product not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "product not found")
	}
	return nil
}

func scanPrice(row pgx.Row) (*commerceDomain.Price, error) {
	var p commerceDomain.Price
	if err := row.Scan(&p.ID, &p.TenantID, &p.ProductID, &p.AmountMinor, &p.Currency, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.Active = true
	return &p, nil
}

// ActivePrice returns the current catalog price.
func (r *ProductRepo) ActivePrice(ctx context.Context, tenantID, productID uuid.UUID) (*commerceDomain.Price, error) {
	row := r.exec.QueryRow(ctx, `SELECT id, tenant_id, product_id, amount_minor, currency, created_at
		FROM commerce_prices WHERE tenant_id = $1 AND product_id = $2 AND active
		ORDER BY created_at DESC LIMIT 1`, tenantID, productID)
	p, err := scanPrice(row)
	if err != nil {
		return nil, db.MapError(err, "price not found")
	}
	return p, nil
}

// ReplacePrice deactivates the old price and inserts the new one. Callers only
// invoke it when the amount or currency actually changed.
func (r *ProductRepo) ReplacePrice(ctx context.Context, tenantID, productID uuid.UUID, price *commerceDomain.Price) error {
	if _, err := r.exec.Exec(ctx, `UPDATE commerce_prices SET active = false
		WHERE tenant_id = $1 AND product_id = $2 AND active`, tenantID, productID); err != nil {
		return db.MapError(err, "price not found")
	}
	_, err := r.exec.Exec(ctx, `INSERT INTO commerce_prices
		(id, tenant_id, product_id, amount_minor, currency, active, created_at)
		VALUES ($1,$2,$3,$4,$5,true,$6)`,
		price.ID, tenantID, productID, price.AmountMinor, price.Currency, price.CreatedAt)
	return db.MapError(err, "price not found")
}

// ---------------------------------------------------------------------------
// Carts
// ---------------------------------------------------------------------------

// CartRepo persists carts and their items.
type CartRepo struct{ exec db.Executor }

const cartSelect = `SELECT id, tenant_id, user_id, status, created_at, updated_at FROM carts`

func scanCart(row pgx.Row) (*commerceDomain.Cart, error) {
	var c commerceDomain.Cart
	if err := row.Scan(&c.ID, &c.TenantID, &c.UserID, &c.Status, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

// OpenCart returns the buyer's open cart, or nil when none exists.
func (r *CartRepo) OpenCart(ctx context.Context, tenantID, userID uuid.UUID) (*commerceDomain.Cart, error) {
	row := r.exec.QueryRow(ctx, cartSelect+` WHERE tenant_id = $1 AND user_id = $2 AND status = 'open'`, tenantID, userID)
	c, err := scanCart(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "cart not found")
	}
	return c, nil
}

// OpenCartForUpdate rechecks open status after any competing cart write commits.
func (r *CartRepo) OpenCartForUpdate(ctx context.Context, tenantID, userID uuid.UUID) (*commerceDomain.Cart, error) {
	row := r.exec.QueryRow(ctx, cartSelect+` WHERE tenant_id = $1 AND user_id = $2 AND status = 'open' FOR UPDATE`, tenantID, userID)
	c, err := scanCart(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "cart not found")
	}
	return c, nil
}

// Insert stores a new open cart.
func (r *CartRepo) Insert(ctx context.Context, c *commerceDomain.Cart) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO carts (id, tenant_id, user_id, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)`, c.ID, c.TenantID, c.UserID, c.Status, c.CreatedAt, c.UpdatedAt)
	return db.MapError(err, "cart not found")
}

const cartItemSelect = `SELECT ci.id, ci.tenant_id, ci.cart_id, ci.product_id, p.offering_id,
	ci.quantity, p.title, COALESCE(pr.amount_minor, 0), COALESCE(pr.currency, ''), pr.id, p.status
FROM cart_items ci
JOIN commerce_products p ON p.tenant_id = ci.tenant_id AND p.id = ci.product_id
LEFT JOIN commerce_prices pr ON pr.tenant_id = ci.tenant_id AND pr.product_id = ci.product_id AND pr.active`

func scanCartItem(row pgx.Row) (*commerceDomain.CartItem, error) {
	var item commerceDomain.CartItem
	var priceID *uuid.UUID
	if err := row.Scan(&item.ID, &item.TenantID, &item.CartID, &item.ProductID, &item.OfferingID,
		&item.Quantity, &item.Title, &item.UnitAmountMinor, &item.Currency, &priceID, &item.ProductStatus); err != nil {
		return nil, err
	}
	if priceID != nil {
		item.PriceID = *priceID
	}
	return &item, nil
}

// Items returns the priced items of a cart.
func (r *CartRepo) Items(ctx context.Context, tenantID, cartID uuid.UUID) ([]commerceDomain.CartItem, error) {
	rows, err := r.exec.Query(ctx, cartItemSelect+` WHERE ci.tenant_id = $1 AND ci.cart_id = $2 ORDER BY ci.created_at ASC`, tenantID, cartID)
	if err != nil {
		return nil, db.MapError(err, "cart not found")
	}
	defer rows.Close()
	out := make([]commerceDomain.CartItem, 0)
	for rows.Next() {
		item, err := scanCartItem(rows)
		if err != nil {
			return nil, db.MapError(err, "cart item")
		}
		out = append(out, *item)
	}
	return out, db.MapError(rows.Err(), "cart items")
}

// Item returns one item of a cart.
func (r *CartRepo) Item(ctx context.Context, tenantID, cartID, itemID uuid.UUID) (*commerceDomain.CartItem, error) {
	row := r.exec.QueryRow(ctx, cartItemSelect+` WHERE ci.tenant_id = $1 AND ci.cart_id = $2 AND ci.id = $3`, tenantID, cartID, itemID)
	item, err := scanCartItem(row)
	if err != nil {
		return nil, db.MapError(err, "cart item not found")
	}
	return item, nil
}

// ItemByProduct returns the cart line for one product, or nil when absent.
func (r *CartRepo) ItemByProduct(ctx context.Context, tenantID, cartID, productID uuid.UUID) (*commerceDomain.CartItem, error) {
	row := r.exec.QueryRow(ctx, cartItemSelect+` WHERE ci.tenant_id = $1 AND ci.cart_id = $2 AND ci.product_id = $3`, tenantID, cartID, productID)
	item, err := scanCartItem(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "cart item not found")
	}
	return item, nil
}

// UpsertItem sets the quantity for one product in the cart, refreshing nothing
// else (title and price are read from the catalog at display time).
func (r *CartRepo) UpsertItem(ctx context.Context, tenantID uuid.UUID, item *commerceDomain.CartItem) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO cart_items (id, tenant_id, cart_id, product_id, quantity, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$6)
		ON CONFLICT (cart_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity, updated_at = EXCLUDED.updated_at`,
		item.ID, tenantID, item.CartID, item.ProductID, item.Quantity, time.Now().UTC())
	return db.MapError(err, "cart item not found")
}

// UpdateQuantity edits one item.
func (r *CartRepo) UpdateQuantity(ctx context.Context, tenantID, cartID, itemID uuid.UUID, quantity int, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE cart_items SET quantity = $4, updated_at = $5
		WHERE tenant_id = $1 AND cart_id = $2 AND id = $3`, tenantID, cartID, itemID, quantity, at)
	if err != nil {
		return db.MapError(err, "cart item not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "cart item not found")
	}
	return nil
}

// DeleteItem removes one item.
func (r *CartRepo) DeleteItem(ctx context.Context, tenantID, cartID, itemID uuid.UUID) error {
	tag, err := r.exec.Exec(ctx, `DELETE FROM cart_items WHERE tenant_id = $1 AND cart_id = $2 AND id = $3`,
		tenantID, cartID, itemID)
	if err != nil {
		return db.MapError(err, "cart item not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "cart item not found")
	}
	return nil
}

// MarkConverted closes the cart after checkout.
func (r *CartRepo) MarkConverted(ctx context.Context, tenantID, cartID uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE carts SET status = 'converted', updated_at = $3
		WHERE tenant_id = $1 AND id = $2 AND status = 'open'`, tenantID, cartID, at)
	return db.MapError(err, "cart not found")
}

// ---------------------------------------------------------------------------
// Orders
// ---------------------------------------------------------------------------

// OrderRepo persists orders and immutable snapshots.
type OrderRepo struct{ exec db.Executor }

const orderSelect = `SELECT id, tenant_id, user_id, status, currency, total_minor, idempotency_key,
	COALESCE(checkout_cart_revision, ''), created_at, updated_at, paid_at, fulfilled_at, canceled_at FROM orders`

func scanOrder(row pgx.Row) (*commerceDomain.Order, error) {
	var o commerceDomain.Order
	if err := row.Scan(&o.ID, &o.TenantID, &o.UserID, &o.Status, &o.Currency, &o.TotalMinor,
		&o.IdempotencyKey, &o.CartRevision, &o.CreatedAt, &o.UpdatedAt, &o.PaidAt, &o.FulfilledAt, &o.CanceledAt); err != nil {
		return nil, err
	}
	return &o, nil
}

// Insert stores the order header.
func (r *OrderRepo) Insert(ctx context.Context, o *commerceDomain.Order) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO orders
		(id, tenant_id, user_id, status, currency, total_minor, idempotency_key, checkout_cart_revision, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10)`,
		o.ID, o.TenantID, o.UserID, o.Status, o.Currency, o.TotalMinor, o.IdempotencyKey, o.CartRevision, o.CreatedAt, o.UpdatedAt)
	return db.MapError(err, "order not found")
}

// InsertItem stores one immutable line snapshot.
func (r *OrderRepo) InsertItem(ctx context.Context, item *commerceDomain.OrderItem) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO order_items
		(id, tenant_id, order_id, product_id, offering_id, title, unit_amount_minor, quantity, line_amount_minor, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9, now())`,
		item.ID, item.TenantID, item.OrderID, item.ProductID, item.OfferingID, item.Title,
		item.UnitAmountMinor, item.Quantity, item.LineAmountMinor)
	return db.MapError(err, "order item not found")
}

// FindByIdempotency returns an existing checkout, or nil when the key is new.
func (r *OrderRepo) FindByIdempotency(ctx context.Context, tenantID, userID uuid.UUID, key string) (*commerceDomain.Order, error) {
	row := r.exec.QueryRow(ctx, orderSelect+` WHERE tenant_id = $1 AND user_id = $2 AND idempotency_key = $3`, tenantID, userID, key)
	o, err := scanOrder(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "order not found")
	}
	items, err := r.Items(ctx, tenantID, o.ID)
	if err != nil {
		return nil, err
	}
	o.Items = items
	return o, nil
}

// Get returns one order.
func (r *OrderRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*commerceDomain.Order, error) {
	row := r.exec.QueryRow(ctx, orderSelect+` WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	o, err := scanOrder(row)
	if err != nil {
		return nil, db.MapError(err, "order not found")
	}
	return o, nil
}

// GetForUpdate locks one order so state changes and refunds are serialized.
func (r *OrderRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*commerceDomain.Order, error) {
	row := r.exec.QueryRow(ctx, orderSelect+` WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, id)
	o, err := scanOrder(row)
	if err != nil {
		return nil, db.MapError(err, "order not found")
	}
	return o, nil
}

// Items returns the immutable lines of an order.
func (r *OrderRepo) Items(ctx context.Context, tenantID, orderID uuid.UUID) ([]commerceDomain.OrderItem, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, tenant_id, order_id, product_id, offering_id, title,
		unit_amount_minor, quantity, line_amount_minor
		FROM order_items WHERE tenant_id = $1 AND order_id = $2 ORDER BY created_at ASC, id ASC`, tenantID, orderID)
	if err != nil {
		return nil, db.MapError(err, "order not found")
	}
	defer rows.Close()
	out := make([]commerceDomain.OrderItem, 0)
	for rows.Next() {
		var item commerceDomain.OrderItem
		if err := rows.Scan(&item.ID, &item.TenantID, &item.OrderID, &item.ProductID, &item.OfferingID,
			&item.Title, &item.UnitAmountMinor, &item.Quantity, &item.LineAmountMinor); err != nil {
			return nil, db.MapError(err, "order item")
		}
		out = append(out, item)
	}
	return out, db.MapError(rows.Err(), "order items")
}

// List returns orders, optionally for one buyer.
func (r *OrderRepo) List(ctx context.Context, tenantID uuid.UUID, userID *uuid.UUID, limit int) ([]commerceDomain.Order, error) {
	query := orderSelect + ` WHERE tenant_id = $1`
	args := []any{tenantID}
	if userID != nil {
		query += ` AND user_id = $2`
		args = append(args, *userID)
	}
	query += ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(len(args)+1)
	args = append(args, limit)
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "orders not found")
	}
	defer rows.Close()
	out := make([]commerceDomain.Order, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, db.MapError(err, "order row")
		}
		out = append(out, *o)
	}
	return out, db.MapError(rows.Err(), "orders")
}

func (r *OrderRepo) MarkPaid(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error {
	return r.transition(ctx, tenantID, id, at, `status = 'paid', paid_at = $3`, `status = 'pending'`)
}

func (r *OrderRepo) MarkFulfilled(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error {
	return r.transition(ctx, tenantID, id, at, `status = 'fulfilled', fulfilled_at = $3`, `status = 'paid'`)
}

func (r *OrderRepo) SetRefundStatus(ctx context.Context, tenantID, id uuid.UUID, status string, at time.Time) error {
	return r.transition(ctx, tenantID, id, at, `status = $4`, `status IN ('paid','fulfilled','partially_refunded')`, status)
}

func (r *OrderRepo) Cancel(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error {
	return r.transition(ctx, tenantID, id, at, `status = 'canceled', canceled_at = $3`, `status = 'pending'`)
}

func (r *OrderRepo) transition(ctx context.Context, tenantID, id uuid.UUID, at time.Time, set, where string, extra ...any) error {
	args := []any{tenantID, id, at}
	args = append(args, extra...)
	query := `UPDATE orders SET ` + set + `, updated_at = $3 WHERE tenant_id = $1 AND id = $2 AND ` + where
	tag, err := r.exec.Exec(ctx, query, args...)
	if err != nil {
		return db.MapError(err, "order not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "the order state changed concurrently")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Payments and provider events
// ---------------------------------------------------------------------------

// PaymentRepo persists provider intents.
type PaymentRepo struct{ exec db.Executor }

const paymentSelect = `SELECT id, tenant_id, order_id, provider, intent_id, status, amount_minor, currency, created_at, updated_at FROM payments`

func scanPayment(row pgx.Row) (*commerceDomain.Payment, error) {
	var p commerceDomain.Payment
	if err := row.Scan(&p.ID, &p.TenantID, &p.OrderID, &p.Provider, &p.IntentID, &p.Status,
		&p.AmountMinor, &p.Currency, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PaymentRepo) Insert(ctx context.Context, p *commerceDomain.Payment) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO payments
		(id, tenant_id, order_id, provider, intent_id, status, amount_minor, currency, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		p.ID, p.TenantID, p.OrderID, p.Provider, p.IntentID, p.Status, p.AmountMinor, p.Currency, p.CreatedAt, p.UpdatedAt)
	return db.MapError(err, "payment not found")
}

// FindByOrder returns the latest payment attempt for an order.
func (r *PaymentRepo) FindByOrder(ctx context.Context, tenantID, orderID uuid.UUID) (*commerceDomain.Payment, error) {
	row := r.exec.QueryRow(ctx, paymentSelect+` WHERE tenant_id = $1 AND order_id = $2 ORDER BY created_at DESC LIMIT 1`, tenantID, orderID)
	p, err := scanPayment(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "payment not found")
	}
	return p, nil
}

// FindByIntent returns a payment by provider intent.
func (r *PaymentRepo) FindByIntent(ctx context.Context, tenantID uuid.UUID, provider, intentID string) (*commerceDomain.Payment, error) {
	row := r.exec.QueryRow(ctx, paymentSelect+` WHERE tenant_id = $1 AND provider = $2 AND intent_id = $3`, tenantID, provider, intentID)
	p, err := scanPayment(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "payment not found")
	}
	return p, nil
}

// SetIntent fills a delayed provider intent.
func (r *PaymentRepo) SetIntent(ctx context.Context, tenantID, id uuid.UUID, intentID string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE payments SET intent_id = $3, updated_at = $4
		WHERE tenant_id = $1 AND id = $2 AND intent_id = ''`, tenantID, id, intentID, at)
	if err != nil {
		return db.MapError(err, "payment not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "the payment already has an intent")
	}
	return nil
}

// MarkStatus moves a payment between states. A stale from-state is a conflict.
func (r *PaymentRepo) MarkStatus(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE payments SET status = $4, updated_at = $5
		WHERE tenant_id = $1 AND id = $2 AND status = $3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "payment not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "the payment state changed concurrently")
	}
	return nil
}

// PaymentEventRepo records verified provider callbacks.
type PaymentEventRepo struct{ exec db.Executor }

// Insert claims an event. A duplicate (provider, event_id) returns false.
func (r *PaymentEventRepo) Insert(ctx context.Context, e *commerceDomain.PaymentEvent) (bool, error) {
	tag, err := r.exec.Exec(ctx, `INSERT INTO payment_events
		(id, tenant_id, payment_id, provider, event_id, event_type, outcome, payload, created_at, processed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10)
		ON CONFLICT (provider, event_id) DO NOTHING`,
		e.ID, e.TenantID, e.PaymentID, e.Provider, e.EventID, e.EventType, e.Outcome,
		string(e.Payload), e.CreatedAt, e.ProcessedAt)
	if err != nil {
		return false, db.MapError(err, "payment event")
	}
	return tag.RowsAffected() > 0, nil
}

// Get returns one recorded event.
func (r *PaymentEventRepo) Get(ctx context.Context, tenantID uuid.UUID, provider, eventID string) (*commerceDomain.PaymentEvent, error) {
	var e commerceDomain.PaymentEvent
	var payload string
	err := r.exec.QueryRow(ctx, `SELECT id, tenant_id, payment_id, provider, event_id, event_type,
		outcome, payload::text, created_at, processed_at
		FROM payment_events WHERE tenant_id = $1 AND provider = $2 AND event_id = $3`,
		tenantID, provider, eventID).Scan(&e.ID, &e.TenantID, &e.PaymentID, &e.Provider, &e.EventID,
		&e.EventType, &e.Outcome, &payload, &e.CreatedAt, &e.ProcessedAt)
	if err != nil {
		return nil, db.MapError(err, "payment event not found")
	}
	e.Payload = []byte(payload)
	return &e, nil
}

// MarkOutcome records the processing decision.
func (r *PaymentEventRepo) MarkOutcome(ctx context.Context, tenantID, id uuid.UUID, outcome string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE payment_events SET outcome = $3, processed_at = $4
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, outcome, at)
	return db.MapError(err, "payment event not found")
}

// ---------------------------------------------------------------------------
// Refunds and settlements
// ---------------------------------------------------------------------------

// RefundRepo persists refunds.
type RefundRepo struct{ exec db.Executor }

const refundSelect = `SELECT id, tenant_id, order_id, payment_id, order_item_id, status, amount_minor,
	currency, reason, provider_refund_id, created_by, created_at, updated_at, completed_at FROM refunds`

func scanRefund(row pgx.Row) (*commerceDomain.Refund, error) {
	var r commerceDomain.Refund
	if err := row.Scan(&r.ID, &r.TenantID, &r.OrderID, &r.PaymentID, &r.OrderItemID, &r.Status,
		&r.AmountMinor, &r.Currency, &r.Reason, &r.ProviderRefundID, &r.CreatedBy,
		&r.CreatedAt, &r.UpdatedAt, &r.CompletedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *RefundRepo) Insert(ctx context.Context, refund *commerceDomain.Refund) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO refunds
		(id, tenant_id, order_id, payment_id, order_item_id, status, amount_minor, currency, reason,
		 provider_refund_id, created_by, created_at, updated_at, completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		refund.ID, refund.TenantID, refund.OrderID, refund.PaymentID, refund.OrderItemID,
		refund.Status, refund.AmountMinor, refund.Currency, refund.Reason, refund.ProviderRefundID,
		refund.CreatedBy, refund.CreatedAt, refund.UpdatedAt, refund.CompletedAt)
	return db.MapError(err, "refund not found")
}

func (r *RefundRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*commerceDomain.Refund, error) {
	row := r.exec.QueryRow(ctx, refundSelect+` WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	refund, err := scanRefund(row)
	if err != nil {
		return nil, db.MapError(err, "refund not found")
	}
	return refund, nil
}

func (r *RefundRepo) MarkStatus(ctx context.Context, tenantID, id uuid.UUID, status, providerRefundID string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE refunds SET status = $3, provider_refund_id = $4,
		completed_at = CASE WHEN $3 = 'succeeded' THEN $5 ELSE completed_at END, updated_at = $5
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, status, providerRefundID, at)
	return db.MapError(err, "refund not found")
}

// Total sums the refunds that reserve money (anything not failed).
func (r *RefundRepo) Total(ctx context.Context, tenantID, orderID uuid.UUID) (int64, error) {
	var total int64
	if err := r.exec.QueryRow(ctx, `SELECT COALESCE(SUM(amount_minor), 0) FROM refunds
		WHERE tenant_id = $1 AND order_id = $2 AND status <> 'failed'`, tenantID, orderID).Scan(&total); err != nil {
		return 0, db.MapError(err, "refund not found")
	}
	return total, nil
}

// ForItem returns a live refund for one order line, if any.
func (r *RefundRepo) ForItem(ctx context.Context, tenantID, orderID, itemID uuid.UUID) (*commerceDomain.Refund, error) {
	row := r.exec.QueryRow(ctx, refundSelect+` WHERE tenant_id = $1 AND order_id = $2 AND order_item_id = $3
		AND status <> 'failed'`, tenantID, orderID, itemID)
	refund, err := scanRefund(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "refund not found")
	}
	return refund, nil
}

// SettlementRepo persists the tenant commerce ledger.
type SettlementRepo struct{ exec db.Executor }

// Insert appends one ledger entry; a duplicate reference is a no-op.
func (r *SettlementRepo) Insert(ctx context.Context, s *commerceDomain.Settlement) (bool, error) {
	tag, err := r.exec.Exec(ctx, `INSERT INTO settlements
		(id, tenant_id, order_id, payment_id, refund_id, kind, reference, amount_minor, currency, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (tenant_id, reference) DO NOTHING`,
		s.ID, s.TenantID, s.OrderID, s.PaymentID, s.RefundID, s.Kind, s.Reference, s.AmountMinor, s.Currency, s.CreatedAt)
	if err != nil {
		return false, db.MapError(err, "settlement not found")
	}
	return tag.RowsAffected() > 0, nil
}

// List returns the newest ledger entries.
func (r *SettlementRepo) List(ctx context.Context, tenantID uuid.UUID, limit int) ([]commerceDomain.Settlement, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, tenant_id, order_id, payment_id, refund_id, kind,
		reference, amount_minor, currency, created_at
		FROM settlements WHERE tenant_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, db.MapError(err, "settlement not found")
	}
	defer rows.Close()
	out := make([]commerceDomain.Settlement, 0)
	for rows.Next() {
		var s commerceDomain.Settlement
		if err := rows.Scan(&s.ID, &s.TenantID, &s.OrderID, &s.PaymentID, &s.RefundID, &s.Kind,
			&s.Reference, &s.AmountMinor, &s.Currency, &s.CreatedAt); err != nil {
			return nil, db.MapError(err, "settlement row")
		}
		out = append(out, s)
	}
	return out, db.MapError(rows.Err(), "settlements")
}

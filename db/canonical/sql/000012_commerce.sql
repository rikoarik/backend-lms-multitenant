-- +goose Up
-- +goose StatementBegin
-- 000012_commerce — WP07 tenant storefront, cart, checkout, payment and refunds.
--
-- Scope (ADR-004): this is the *tenant commerce* ledger. The platform SaaS
-- subscription ledger in 000006 (plan_versions, tenant_subscriptions,
-- tenant_change_log) stays separate: a course sale never mutates a SaaS invoice
-- or entitlement, and a SaaS renewal never lands in `settlements`.
--
-- Money is integer minor units plus an explicit ISO-4217 currency. IDR has zero
-- decimals, so 1 IDR = 1 minor unit. No floating point is stored.
--
-- Prices are catalog rows. An order snapshots its title and amount at checkout,
-- so later catalog edits cannot rewrite an old order. `orders` is protected by
-- a unique client idempotency key; provider webhooks by a unique
-- `(provider, event_id)` pair. Payment provider, invoice/tax/dunning and real
-- bank settlement remain deferred to G1.


-- ---------------------------------------------------------------------------
-- Catalog
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS commerce_products (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  -- offering_id points at the WP04 course offering sold by this listing. It is
  -- intentionally not a cross-module foreign key: commerce never writes the
  -- learning schema and the learning module owns offering lifecycle.
  offering_id uuid NOT NULL,
  slug text NOT NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'archived')),
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, slug)
);
CREATE INDEX IF NOT EXISTS commerce_products_tenant_status_idx
  ON commerce_products (tenant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS commerce_products_tenant_offering_idx
  ON commerce_products (tenant_id, offering_id);

CREATE TABLE IF NOT EXISTS commerce_prices (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  product_id uuid NOT NULL REFERENCES commerce_products(id) ON DELETE CASCADE,
  amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
  currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS commerce_prices_tenant_product_idx
  ON commerce_prices (tenant_id, product_id, created_at DESC);
-- One active catalog price per product; history is retained for audit.
CREATE UNIQUE INDEX IF NOT EXISTS commerce_prices_one_active_idx
  ON commerce_prices (tenant_id, product_id)
  WHERE active;

-- ---------------------------------------------------------------------------
-- Cart (one open cart per buyer per tenant)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS carts (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'converted', 'abandoned')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS carts_one_open_idx
  ON carts (tenant_id, user_id)
  WHERE status = 'open';
CREATE INDEX IF NOT EXISTS carts_tenant_user_idx
  ON carts (tenant_id, user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS cart_items (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  cart_id uuid NOT NULL REFERENCES carts(id) ON DELETE CASCADE,
  product_id uuid NOT NULL REFERENCES commerce_products(id) ON DELETE CASCADE,
  quantity integer NOT NULL CHECK (quantity > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (cart_id, product_id)
);
CREATE INDEX IF NOT EXISTS cart_items_tenant_cart_idx
  ON cart_items (tenant_id, cart_id);
CREATE INDEX IF NOT EXISTS cart_items_tenant_product_idx
  ON cart_items (tenant_id, product_id);

-- ---------------------------------------------------------------------------
-- Orders and immutable checkout snapshots
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS orders (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  status text NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'paid', 'fulfilled', 'partially_refunded', 'refunded', 'canceled')),
  currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  total_minor bigint NOT NULL CHECK (total_minor >= 0),
  -- The client supplies this once; a retry must return the same order.
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  paid_at timestamptz,
  fulfilled_at timestamptz,
  canceled_at timestamptz,
  UNIQUE (tenant_id, user_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS orders_tenant_user_idx
  ON orders (tenant_id, user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS orders_tenant_status_idx
  ON orders (tenant_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS order_items (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  order_id uuid NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  -- product_id / offering_id are snapshots. Products may be archived or
  -- offerings changed after checkout; the order keeps its original reference.
  product_id uuid NOT NULL,
  offering_id uuid NOT NULL,
  title text NOT NULL,
  unit_amount_minor bigint NOT NULL CHECK (unit_amount_minor >= 0),
  quantity integer NOT NULL CHECK (quantity > 0),
  line_amount_minor bigint NOT NULL CHECK (line_amount_minor >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (order_id, product_id)
);
CREATE INDEX IF NOT EXISTS order_items_tenant_order_idx
  ON order_items (tenant_id, order_id);
CREATE INDEX IF NOT EXISTS order_items_tenant_product_idx
  ON order_items (tenant_id, product_id);
CREATE INDEX IF NOT EXISTS order_items_tenant_offering_idx
  ON order_items (tenant_id, offering_id);

-- ---------------------------------------------------------------------------
-- Payment attempts, verified provider events and refunds
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS payments (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  order_id uuid NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  provider text NOT NULL,
  -- Empty while a real provider has not answered yet; a retry fills it in.
  intent_id text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'succeeded', 'failed', 'partially_refunded', 'refunded')),
  amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
  currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS payments_tenant_order_idx
  ON payments (tenant_id, order_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS payments_intent_idx
  ON payments (tenant_id, provider, intent_id)
  WHERE intent_id <> '';

CREATE TABLE IF NOT EXISTS payment_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  -- Null only while an event is being resolved; a verified event normally
  -- links to the payment it settled.
  payment_id uuid REFERENCES payments(id) ON DELETE SET NULL,
  provider text NOT NULL,
  event_id text NOT NULL,
  event_type text NOT NULL,
  outcome text NOT NULL DEFAULT 'received'
    CHECK (outcome IN ('received', 'processed', 'ignored', 'rejected')),
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz,
  -- A provider retries the same event id; exactly one row may record it.
  UNIQUE (provider, event_id)
);
CREATE INDEX IF NOT EXISTS payment_events_tenant_payment_idx
  ON payment_events (tenant_id, payment_id);
CREATE INDEX IF NOT EXISTS payment_events_tenant_created_idx
  ON payment_events (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS refunds (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  order_id uuid NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  payment_id uuid NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
  -- A line refund names its order item; a full refund leaves this null.
  order_item_id uuid REFERENCES order_items(id) ON DELETE RESTRICT,
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'failed')),
  amount_minor bigint NOT NULL CHECK (amount_minor > 0),
  currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  reason text NOT NULL,
  provider_refund_id text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz
);
CREATE INDEX IF NOT EXISTS refunds_tenant_order_idx
  ON refunds (tenant_id, order_id, created_at DESC);
CREATE INDEX IF NOT EXISTS refunds_tenant_payment_idx
  ON refunds (tenant_id, payment_id);
-- One live refund per line, and one live full-order refund. A failed attempt
-- keeps its history and no longer reserves money.
CREATE UNIQUE INDEX IF NOT EXISTS refunds_one_live_line_idx
  ON refunds (tenant_id, order_item_id)
  WHERE order_item_id IS NOT NULL AND status <> 'failed';
CREATE UNIQUE INDEX IF NOT EXISTS refunds_one_live_full_idx
  ON refunds (tenant_id, order_id)
  WHERE order_item_id IS NULL AND status <> 'failed';

-- ---------------------------------------------------------------------------
-- Tenant settlement ledger (separate from the WP02 SaaS ledger)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS settlements (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  order_id uuid NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
  payment_id uuid REFERENCES payments(id) ON DELETE SET NULL,
  refund_id uuid REFERENCES refunds(id) ON DELETE SET NULL,
  kind text NOT NULL CHECK (kind IN ('sale', 'refund', 'adjustment')),
  -- Stable logical key, e.g. sale:<order>, refund:<refund>. The unique pair
  -- makes settlement replay a no-op instead of a double entry.
  reference text NOT NULL,
  -- Signed minor units: a sale is positive, a refund is negative.
  amount_minor bigint NOT NULL,
  currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, reference)
);
CREATE INDEX IF NOT EXISTS settlements_tenant_created_idx
  ON settlements (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS settlements_tenant_order_idx
  ON settlements (tenant_id, order_id);

-- ---------------------------------------------------------------------------
-- ---------------------------------------------------------------------------
-- Public storefront resolution. An anonymous buyer must resolve a tenant by
-- slug before any tenant-scoped query can run, but `tenants` is protected by
-- RLS and exposes only member/platform/self access. This function is a narrow
-- SECURITY DEFINER projection: it returns only public identity (id, slug, name)
-- for a live tenant, never membership, billing or configuration data.
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public_tenant_by_slug(text)
RETURNS TABLE (tenant_id uuid, slug text, name text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT t.id, t.slug, t.name
  FROM public.tenants t
  WHERE t.slug = $1 AND t.lifecycle IN ('trial', 'active')
  LIMIT 1
$$;
REVOKE ALL ON FUNCTION public_tenant_by_slug(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_tenant_by_slug(text) TO dexotic_app;

-- RLS: deny-by-default tenant scope on every commerce table. The runtime role
-- (dexotic_app) is not the owner and cannot bypass RLS.
-- ---------------------------------------------------------------------------

DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'commerce_products', 'commerce_prices', 'carts', 'cart_items',
    'orders', 'order_items', 'payments', 'payment_events', 'refunds',
    'settlements'
  ];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_access', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)',
      t || '_tenant_access', t);
  END LOOP;
END $$;

GRANT SELECT, INSERT, UPDATE, DELETE ON
  commerce_products, commerce_prices, carts, cart_items,
  orders, order_items, payments, payment_events, refunds, settlements
TO dexotic_app;

-- +goose StatementEnd

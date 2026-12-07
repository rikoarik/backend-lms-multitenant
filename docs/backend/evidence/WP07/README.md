# WP07 evidence — commerce (FR-17)

Date: 2026-12-06
Status: module implemented, migration applied to `dexotic_lms_dev` and
`dexotic_lms_test`, handler mounted in `apps/api/main.go`, paid access wired
through lead-added learning methods, OpenAPI fragment merged, and the end-to-end
script passes **53/53** against the real Go API, PostgreSQL and the learning
module. Real merchant/payment sandbox, invoice/tax/dunning and bank settlement
remain deferred to G1. G0–G5 remain unapproved. Every endpoint is
`x-provisional: true`.

## Scope verified

- Tenant storefront catalog (`commerce_products`, `commerce_prices`): draft /
  active / archived listings, one active price per product, public read of
  active listings only, staff create/update gated to owner/admin.
- Anonymous storefront resolution: `public_tenant_by_slug(text)` is a narrow
  `SECURITY DEFINER` projection that returns only `tenant_id, slug, name` for a
  `trial|active` tenant. `tenants` stays RLS-protected; an anonymous buyer never
  gets membership or billing data.
- Buyer cart (`carts`, `cart_items`): one open cart per buyer per tenant, add is
  idempotent per product, update/remove, subtotal in integer minor units, mixed
  currencies rejected, and the cart view reads current catalog amounts.
- Checkout (`orders`, `order_items`, `payments`): server snapshots title, unit
  amount, quantity and line amount; the total is overflow-checked integer
  arithmetic; a client idempotency key is mandatory and a retry returns the same
  order (`reused=true`), never a second intent. The provider reference
  `order:<id>` is the provider-side idempotency key.
- Order state machine (`pending → paid → fulfilled → refunded|partially_refunded`,
  plus `canceled` from `pending`): illegal transitions are rejected in the domain
  package and enforced again on the database update (`WHERE status = ...`).
- Payment webhook (`payment_events`): the provider adapter verifies the
  signature; the service claims the event with a unique `(provider, event_id)`
  row before any mutation, so a retry is a no-op. Paid transitions
  `pending → paid`, grants paid learning access through `EnrollmentGrantor`,
  appends a sale settlement entry, then transitions `paid → fulfilled` in one
  transaction. Amount/currency mismatches are recorded as `rejected`; unknown
  event types are recorded as `ignored`; a failed payment cancels a pending
  order.
- Refunds (`refunds`, `settlements`): owner/admin only; line and full-order
  refunds; amounts are computed from stored rows; over-refund, a second live
  refund of the same line/order, and a client amount that does not match are
  rejected. A successful refund writes the refund row, updates order/payment
  status, appends a negative settlement entry, and revokes paid access for the
  affected offerings.
- Tenant settlement ledger (`settlements`) is separate from the WP02 SaaS
  subscription ledger; it is never an invoice and never mixes with
  `tenant_subscriptions` / `tenant_change_log`.
- Entitlement gate: every tenant route requires the effective `learning` module
  through the existing `ModuleGate`; a missing resolver fails closed. A missing
  `PaymentProvider`, `EnrollmentGrantor` or `StorefrontDirectory` fails closed
  with `unavailable` (503) instead of falling back to the local stub.
- Tenant RLS on all ten commerce tables; the integration test proves
  cross-tenant reads return nothing, cross-tenant inserts are rejected, and a
  cross-tenant order read/refund is denied.

## Migration

`db/migrations/000012_commerce.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -q -f` (exit 0 on both).

- 10 new tables: `commerce_products`, `commerce_prices`, `carts`, `cart_items`,
  `orders`, `order_items`, `payments`, `payment_events`, `refunds`,
  `settlements`.
- 1 public projection: `public_tenant_by_slug(text)`, `SECURITY DEFINER`,
  executable by `dexotic_app` only.
- Tenant RLS policy on each table (`tenant_id = current_setting('app.tenant_id')`),
  and `SELECT, INSERT, UPDATE, DELETE` granted to `dexotic_app`.
- FK indexes on product/offering, cart, order, payment, refund and settlement
  references; partial unique index for the single active price; partial unique
  indexes for one live line refund and one live full refund; unique
  `(tenant_id, user_id, idempotency_key)` on orders; unique
  `(provider, event_id)` on `payment_events`; unique `(tenant_id, reference)` on
  `settlements`; partial unique `(tenant_id, provider, intent_id)` on payments
  while the intent id is non-empty.
- Databases after `000001`–`000011` + `000012` + `000013`: **83 tables**,
  **82 RLS-enabled tables**, **106 policies**. The WP07 slice contributes
  **10 tables and 10 policies**.

## Composition-root wiring (lead-owned, applied)

- `commerceAccessor` reuses the tenancy workspace lookup; `commerceGate`
  reuses the `learning` entitlement; `learningGrantor` adapts the two new
  learning methods.
- `internal/learning/application/paid_access.go` adds `GrantPaidAccess` and
  `RevokePaidAccess`. They are idempotent, run in a tenant-scoped transaction,
  create or reactivate the enrollment row, and never read commerce tables.
  `ApplyEnrollment` still refuses a self-service paid enroll; payment is the
  only path to a paid seat.
- `internal/commerce/infrastructure/postgres/directory.go` resolves the public
  storefront through `db.Pool.Do` with an empty scope (the projection is the
  authorization boundary).
- The payment provider is `commercePayment.NewStub()` only outside production;
  production uses `NewUnavailable()` and every provider-dependent use case fails
  closed with `503` until G1 selects a merchant provider.
- `commerceHandler.PublicRoutes(v)` (storefront + webhook) and
  `commerceHandler.TenantRoutes(p)` are mounted in `apps/api/main.go`.

## Commands and results (real)

| Command | Result |
|---|---|
| `gofmt -w apps/api/main.go internal/commerce/infrastructure/postgres/directory.go internal/learning/application/paid_access.go` | EXIT 0 |
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test -count=1 ./internal/commerce/... ./internal/learning/...` | EXIT 0 — `commerce/domain`, `commerce/transport/http`, `learning/domain` ok |
| `go test ./...` | EXIT 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_test?host=/tmp&sslmode=disable go test -count=1 -tags=integration -race ./internal/commerce/infrastructure/postgres_test/` | EXIT 0 — `ok … 1.088s` |
| `psql -d dexotic_lms_dev -v ON_ERROR_STOP=1 -q -f db/migrations/000012_commerce.sql` | EXIT 0 |
| `psql -d dexotic_lms_test -v ON_ERROR_STOP=1 -q -f db/migrations/000012_commerce.sql` | EXIT 0 |
| `node tools/guard-backend.mjs` | EXIT 0 — `backend guard: OK` |
| `npm run baseline:check` | EXIT 0 — `baseline: OK — 8 specifications unchanged` |
| OpenAPI merge | `contracts/openapi/v1.yaml` at `0.0.9-wp07-provisional`: 120 paths, 209 schemas, 7 parameters, 142 operations; 14 commerce paths / 16 operations added, all `x-provisional: true` |
| `bash docs/backend/evidence/WP07/wp07-e2e.sh` | EXIT 0 — **53 passed, 0 failed** |

## Defects found and fixed while verifying

1. **E2E script scheduled an unpublished course.** `POST /learning/offerings`
   rejects a course without a published version (`409 only a published course
   can be scheduled`), and publishing requires at least one section
   (`400 at least one section is required`). The script now saves a one-section
   draft and publishes it before scheduling the paid offering.
2. **Anonymous storefront resolution had no legal path.** `tenants` is
   RLS-protected by member/platform/self policies, so a public storefront lookup
   could not read it. Migration `000012` now creates the narrow
   `public_tenant_by_slug` projection instead of weakening RLS.
3. **No learning method could grant a paid seat.** `GrantPaidAccess` /
   `RevokePaidAccess` were added to the learning application (lead-owned change)
   and adapted by `learningGrantor`, so commerce never writes learning tables.
4. The E2E script now prints the response body on failure, which is how the two
   script defects above were diagnosed.

## Test coverage

- Unit (`internal/commerce/domain/commerce_test.go`): order total, price
  snapshot independence, the state machine, over-refund, remaining-refund
  arithmetic and checkout idempotency key guards.
- Transport (`internal/commerce/transport/http/handler_test.go`, `httptest`):
  product creation, storefront read, cart add, checkout, repeated checkout (same
  order), signed paid webhook, duplicate webhook (one grant), refund/deny,
  rejected client amount, over-refund, settlements, role and input guards,
  fail-closed provider/gate behaviour, and settlement-ledger access (finance and
  learner denied, owner/admin allowed).
- Integration + race (`internal/commerce/infrastructure/postgres_test`), build
  tag `integration`: RLS isolation across all ten tables, cross-tenant inserts
  rejected, duplicate webhook is a no-op, cross-tenant order read/refund denied,
  and refund revokes paid access.

## End-to-end flow (executed)

`docs/backend/evidence/WP07/wp07-e2e.sh` against the API on `:8099`,
PostgreSQL and `v0.0.9-wp07-provisional`:

1. Health, four accounts, two tenants, `learning` module + published plan +
   subscription.
2. Learner invite/accept; course create, one-section draft, publish.
3. Paid offering (`access=paid`, cohort, capacity 10).
4. Staff product create (`active`, 250000 IDR); anonymous storefront list/detail.
5. Empty cart, add, quantity update, subtotal `250000`, re-add stays one line.
6. Checkout with idempotency key → `201`, snapshotted total `500000`.
7. Repeated checkout → `200`, same order, `reused=true`.
8. Signed `local-stub` paid webhook → `200`, order `fulfilled`.
9. Duplicate webhook → `200`, `duplicate=true`, no second grant.
10. Unsigned webhook → `403`.
11. Learner opens the paid offering (`200`) because the grant landed.
12. Owner refund → `201`, `refunded`, `remainingMinor=0`; learner access
    revoked (`403/404`); second refund `409`; learner refund `403`.
13. Cross-tenant order read/product/refund denied; tenant B ledger empty.

## Contract

`docs/backend/contracts/wp07.openapi.yaml` (fragment) merged into
`contracts/openapi/v1.yaml`: 14 paths / 16 operations — 3 public (storefront
list/detail, provider webhook) and 13 tenant operations under
`/tenants/{tenantSlug}/commerce/*` (the cart-item path carries PUT and DELETE).
All operations carry `x-provisional: true`. The webhook route includes the
tenant slug because RLS needs a resolvable tenant scope before the provider
payload is applied; that shape is provisional. The fragment's duplicate
`Envelope`/`ErrorEnvelope` schemas were not merged because the canonical
contract already defines the response envelope convention.

## Out of scope / deferred (G1)

- Real merchant/payment provider sandbox and credentials. Only a deterministic
  local simulator (`local-stub`) and a fail-closed `Unavailable` provider exist;
  no provider SDK was added.
- Invoice, tax, dunning, proration and usage ledger (WP02/G1). `settlements` is a
  tenant commerce ledger, not an invoice.
- Real bank settlement/payout execution.
- Storefront ad-hoc discounts, coupons, tax-inclusive pricing.

## Known blockers

- **Provider selection (G1):** no merchant provider is approved. Production
  wiring fails closed with `503`; the stub is local-only and documented as such.
- **Module key decision:** there is no `commerce` module definition in
  `module_definitions`, so WP07 reuses the existing `learning` entitlement gate.
  If a separate `commerce` entitlement is required, that is a lead/G1 decision.
- **Offering validity at product creation:** `commerce_products.offering_id` is
  not validated against `course_offerings` (no cross-module read port).
  Invalidity is rejected fail-closed by the grantor at fulfilment.
- **Settlement execution:** the ledger records sales/refunds; payout execution
  and reconciliation are not implemented.

## Files

- `db/migrations/000012_commerce.sql`
- `internal/commerce/**`
- `internal/learning/application/paid_access.go` (lead-owned addition)
- `apps/api/main.go` (composition-root wiring)
- `contracts/openapi/v1.yaml` (WP07 increment)
- `docs/backend/contracts/wp07.openapi.yaml`
- `docs/backend/evidence/WP07/wp07-e2e.sh`
- `docs/backend/evidence/WP07/README.md`

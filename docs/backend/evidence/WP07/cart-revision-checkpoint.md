# WP07 cart-revision checkout checkpoint

Checkout is now bound to the cart and amount the buyer reviewed. The checkout screen shows a server-issued cart revision, the live adapter refuses to submit without one, and Go rejects the request when the locked cart no longer matches that revision or its authoritative prices. The submitted workspace is resolved by slug and must be one of the caller's memberships. A confirmed response renders the actual order and payment state, including on an idempotent retry.

## Backend implementation

- `domain.CartItem` carries `PriceID` and `ProductStatus`; cart reads use `LEFT JOIN commerce_prices` so an unavailable or unpriced line is visible rather than hidden.
- `priceCart` sums returned lines with an overflow guard, only derives a revision when every line is active and priced and the total is positive, and leaves the revision empty otherwise. An empty or unsaleable cart fails checkout (`validation` for empty, `conflict` for unsaleable).
- `cartRevision` is a SHA-256 hex digest over the version tag, cart ID, tenant ID, buyer ID and the priced lines sorted by item ID. It is a precondition, not a credential: it proves the buyer saw these lines and prices.
- `Checkout` requires a 64-hex `cartRevision`, validates it against the locked cart (same `OpenCartForUpdate` lock as cart edits), and rejects a mismatch with `conflict` before creating an order or calling the payment provider.
- `Order.CartRevision` is persisted (`orders.checkout_cart_revision`, migration `000028_commerce_cart_revision.sql`, nullable with a `^[0-9a-f]{64}$` check). The order claim and provider call stay inside one transaction, so a failed provider call leaves no half-order.
- `reuseCheckout` reports only stored order/payment state. A key already spent on a different revision is `conflict`; an order without a payment intent fails closed (`unavailable`, reconciliation required) instead of creating a second intent.
- The contract requires `cartRevision` on `CommerceCheckoutInput` and exposes `CommerceCart.revision`; the migration is proposed and unapplied.

## Web integration

- `CheckoutPayload.quote.revision` is mapped from the server cart. When the server withholds a revision (empty cart, unpriced or inactive line) the submit button is disabled with a `disabledReason`; no client-side reprice is attempted.
- `CheckoutInput` now carries the displayed `tenantSlug`. `submitCheckout` resolves the membership by slug (never the active workspace by default), refuses an unknown workspace, derives the idempotency key from the displayed revision (`cart:<revision>`), and verifies the returned scope and order ID.
- `CheckoutScreen` passes `data.scope.slug` and `data.quote.revision`. It renders a "Server receipt" card from the Go response (order ID, server-formatted amount, order status, payment status) and states when an idempotent retry reused an existing order. The status comes from the API; the screen never claims a charge.
- `reQuoteCheckout` also targets the displayed workspace. Demo checkout behavior and fixtures are unchanged; the demo runtime returns no receipt and therefore shows no receipt card.

## Verification

- `TestCheckoutRequiresDisplayedCartRevision` (existing): stale revision after a cart edit returns 409 with no order created, the fresh revision returns 201 with the repriced total, and a key bound to another revision returns 409.
- `TestCheckoutRejectsCartRepricedSinceDisplay` (new): repricing the listing after display changes the revision, the stale revision returns 409 with zero orders, the current revision returns 201 at the new price, checkout converts the cart, re-adding opens a new cart with a new revision, and the spent key is rejected while a new key creates a second order.
- `lib/api/live/checkout-screen.test.tsx` (new, 2 cases): the real screen plus live adapter sends the displayed workspace and `cart:<revision>`, then renders the API receipt; a reused key renders "paid"/"succeeded" and the reuse note without a "pending" claim.
- Commerce adapter/feature suites (48 cases) and the full web suite (454 tests across 35 files) passed. Full `go test ./...`, `go vet ./...`, the commerce race suite, `npm run guard:backend`, `npm run guard:integration`, `npm run verify:static` and `npm run build` (including the no-demo bundle check) passed.
- `wp07-e2e.sh`, `wp16-e2e.sh` and `nfr-nfr01-nfr07.sh` were updated to pass `cartRevision` (and assert the stale-revision rejection in WP07); `bash -n` passed. These scripts were **NOT_RUN** in this slice.

## NOT_RUN / open

- Real PostgreSQL lock contention, RLS, migration/rollback and the cart lock-wait path: no authorized disposable database (`initdb` cannot resolve the local user). Migration `000028` is unapplied; versions `000020`/`000021` remain duplicated.
- Real payment gateway, settlement/KYB, durable provider reconciliation and sandbox webhook evidence: no approved provider credentials.
- Browser and native-flow smoke: Next.js dev fails to start an FSEvent stream and Chromium would not launch; no click-through of this receipt was observed in a browser.
- Checkout entitlement/access precondition for restricted listings, paid-capacity reservation and refund reconciliation remain unimplemented policy work.
- Navigation, network and provider results here are isolated or mocked HTTP, not database, browser or payment-provider proof. No deployment or G0–G5 approval is claimed.

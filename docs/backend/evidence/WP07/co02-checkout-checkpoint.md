# WP07 / CO-02: cart and checkout (live slice)

Date: 2026-12-09
Status: cart/checkout slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as CO-01/CO-04/IN-01/IN-02/AT-01/AT-02/AU-03. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`CO-02` (`/t/[slug]/commerce/checkout`, `CheckoutScreen` in `frontend/features/commerce/screens.tsx:122-301`) uses the registered live loader `CO-02` (`mapCheckout` in `commerce.ts:486-573`): `GET /tenants/{tenantSlug}/commerce/cart`; the server cart is the only total (no quote object, tax `notReportedMoney()`). Actions: `reQuoteCheckout` (re-reads the cart, `saved`), `submitCheckout` (`POST …/checkout` with `idempotencyKey: cart:${cartRevision}`, `cartRevision`, `provider: ""`; receipt only when the response scope matches and the server returns an order ID), `refreshCheckoutStatus` (`GET …/checkout/{orderId}`, read-only). No Go/OpenAPI change was needed or made: cart/checkout/orders already exist (`service.go` Cart/AddCartItem/Checkout/Order/Orders), and the payment provider is the deterministic local stub wired outside production (`backend/apps/api/main.go:935`, `ModeSimulator`); production would wire `NewUnavailable()` and fail closed. Checkout therefore creates a **pending** order only — no money is charged and no payment is confirmed, which the screen, loader, and this test all state.

Verified flow: REST fixture publishes the seeded course, creates a paid cohort offering and one `active` product (`250000 IDR`) as owner; registers a learner, invites/accepts by token, and adds the product to the learner's server cart (`quantity: 2` → subtotal `500000 IDR`, 64-hex revision; empty cart returns `items: []` first). In the browser the **learner** signs in (return to `/t/{slug}/commerce/checkout`), sees `Cart and quote`, the `Checkout Course` line (`Quantity 2 · unit Rp 250.000`, line total `Rp 500.000`), quote subtotal/tax/total (`Rp 500.000`/`—`/`Rp 500.000`), the `Server cart total` badge, the `Payment is not connected` notice, and an enabled `Submit checkout`, with zero browser writes. `Re-read server cart` produces a fresh cart GET 200 and unchanged totals with zero writes (its confirmation alert is unmounted by the screen reload on `saved`; see iterations). `Submit checkout` performs exactly one `POST …/commerce/checkout` under the tenant prefix; the alert states the order is pending and no money charged, and the `Server receipt` card shows `pending`. REST re-read: the learner's orders list has exactly 1 order `{status: pending, totalMinor: 500000, currency: IDR}` with the product title in its items. `Refresh order status` reads the same stored order (alert `as last reported by the provider`); orders length stays 1. A REST repeat checkout with the same key `cart:${revision}` and revision returns 200, the same order id, `reused: true` (the browser key derivation is `cart:${cartRevision}`, `commerce.ts:1316`).

Denials (REST, real Go): a non-member outsider gets 404 (no `data`) on both `GET …/commerce/orders` and `GET …/commerce/cart` for this tenant; unauthenticated cart read → 401 or 403, no `data`. Cart/orders are scoped to the caller (`Orders` filters to `actor.UserID` unless staff `CanViewOrders`), so no cross-buyer leakage is claimed beyond these pins.

Iterations: `pw-co02` failed only on the re-read alert assertion (the click reloads the screen, unmounting the `was re-read` alert — same pattern as CO-04); fixed test-only to await the fresh cart GET 200 plus unchanged totals/zero writes. `pw-co02b` failed only in the ID phase: after checkout the cart is converted, so the reloaded page honestly shows `Cart is empty`/`Keranjang kosong`, not `Rp 500.000`; fixed test-only. `pw-co02c` PASS (4.2s). CO-04 was also rerun after its two review tightenings (`Active` badge assertion, description in REST re-read): `pw-co04c` PASS. No product code changed for these failures.

## Environment

Same disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.pmLVji`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice), delivery sink on `127.0.0.1:18443`. Owners/learners verified via real registration (+ inbox verification for owners). No existing DB touched. Web stopped and demo runtime restored after the run.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `checks out a cart from Go` (`pw-co02c`) | PASS, 1 test (4.2s). Iterations `pw-co02` (alert unmounted by reload) and `pw-co02b` (ID-phase price after cart conversion) were test-only locator fixes. Sign-in return to `/t/{slug}/commerce/checkout` (learner session). |
| Cart fixture (REST) | PASS. Empty cart `items: []`; add `quantity: 2` → 201, `subtotalMinor: 500000 IDR`, 1 item, revision matches `/^[0-9a-f]{64}$/`. |
| Browser read + re-read | PASS. Heading, product title, quantity, a displayed `Rp 500.000` value, badge and notice asserted. `Re-read server cart` → fresh GET 200, displayed amount unchanged, zero tenant-prefix writes. Unit price, tax, and individual quote values were not separately asserted. |
| Browser checkout, exactly one write | PASS. One `POST …/checkout` under tenant prefix; alert pending/no-charge; `Server receipt` card; REST orders length 1 `{pending, 500000, IDR}` + item title. |
| Status refresh + idempotent reuse (REST) | PASS. Refresh alert; orders still length 1. Repeat `POST` same key/revision → 200, same order id, `reused: true`. |
| Outsider/unauthenticated denial (REST) | PASS. Outsider orders+cart 404 no `data`; unauthenticated cart 401/403 no `data`. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Keranjang dan penawaran`, `Keranjang`, `Penawaran harga`, `Kirim checkout`, `Keranjang kosong` (post-checkout converted cart), `scrollWidth <= 390`. Screenshot `co02-mobile-id.png`. |
| Abort/retry | PASS. First `GET …/commerce/cart` aborted; `Coba lagi` retry got a real 200 (URL+status predicate), ID heading restored. |
| Page errors | PASS. `errors == []`; browser writes after reset `== []`. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on `workspace.spec.ts` + `id/commerce.ts`, and unit `lib/api/live/modules/commerce.test.ts` + `features/commerce/commerce.test.tsx` (2 files/62 tests) all PASS.

ID keys added in this slice (in `frontend/lib/i18n/catalog/id/commerce.ts`): `Submit checkout`, `Re-read server cart`. Browser-proven localized in the ID phase: `Kirim checkout` (plus pre-existing `Keranjang dan penawaran`/`Keranjang`/`Penawaran harga`/`Keranjang kosong`). The checkout/payment-note/policy strings and the dynamic alert messages (`Order … is pending…`, `was re-read…` template) are catalog/code text not asserted in ID; no ID claim is made for them.

## Remaining limits

- `NOT_RUN`: paid webhook → fulfilled order → enrollment grant (WP07 HTTP script territory, not this browser slice); stale-revision 409 in browser (REST-only in `wp07-e2e.sh`); quantity edit/remove cart-scoped UI (no cart-edit controls on this screen); tax/quote-expiry (not modelled by the API); production provider (fail-closed `Unavailable`).
- CO-03 my-orders, CO-05 ops/refund, CO-06 settlements/export remain separate slices.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.

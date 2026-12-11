# WP07 order-status refresh checkpoint

The commerce checkout status endpoint already existed in Go and the provisional contract, but nothing in the web app read it. After the payment webhook moved an order past pending, the buyer saw a stale receipt until a full page reload. This slice connects that endpoint as a read-only refresh on the receipt card.

## Backend implementation

- No backend change was required. `GET /tenants/{tenantSlug}/commerce/checkout/{orderId}` returns the order, its items and its payment as stored.
- Visibility is enforced in the service: the order must belong to the caller unless the role has `CanViewOrders`, otherwise it is reported as not found. The workspace slug is resolved with the same `WorkspaceAccess` check as the rest of commerce.
- This is a read: no intent, charge, refund or order mutation is created. The OpenAPI operation `getCommerceCheckoutStatus` (`200` / `404`) was already declared; the contract did not change.

## Web integration

- `commerce.client.ts` gained `checkoutStatus(slug, orderId)` for the documented path.
- New port action `refreshCheckoutStatus({ orderId, tenantSlug })`:
  - requires both the order and the displayed workspace, otherwise returns `blocked`/`validation_error` without a request;
  - resolves the membership by slug (never the active workspace);
  - rejects a response whose scope or order ID differs from the screen;
  - returns the API-reported order and payment state as a receipt, with the message "… as last reported by the provider".
- `CheckoutScreen` keeps the receipt in its own state, so a failed refresh cannot drop an order reference that was already recorded. The receipt card now has a "Refresh order status" button (disabled while a request is in flight). A successful refresh updates the order/payment status and the alert.
- Demo runtime returns an explicit `blocked` message ("no server order status feed"); the demo receipt card never appears because demo checkout returns no receipt. No layout, route, token or fixture changed.

## Verification

- `lib/api/live/modules/commerce.test.ts` (3 new cases, 41 in the file): reads the displayed order without a charge, returns `pending` / `requires payment`, sends `GET`; refuses a response for a different order (`blocked`, "does not match"); requires the displayed workspace and sends no request without it.
- `lib/api/live/checkout-screen.test.tsx` (3 cases): submit + receipt, reused key, and submit → refresh showing `paid` / `succeeded` from the status endpoint against the displayed workspace path.
- Full web suite: 458 tests across 35 files passed. `npm run typecheck`, `npm run lint`, `npm run guard:backend`, `npm run guard:integration`, `npm run guard:tokens`, `npm run guard:architecture`, `npm run guard:routes`, `npm run verify:static` and `npm run build` (no-demo bundle check) passed.
- Indonesian catalog entries were added for the three new `t()` strings; the i18n coverage test passed.

## NOT_RUN / open

- A real webhook-driven `pending → paid` transition was not exercised: no approved provider/gateway credentials. The refresh proves the read path against mocked HTTP only.
- Provider status strings beyond the stubbed values, partial refunds and settlement timing are unverified.
- Browser click-through of the refresh control was not run (dev server FSEvent failure / Chromium launch failure as recorded in the cart-revision checkpoint).
- PostgreSQL RLS, migration execution and deployment were not exercised. No gate approval is claimed.

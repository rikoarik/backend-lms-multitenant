# FE09 acceptance — course commerce (CO-01..CO-06)

Dependencies: FE02 (tenant billing), FE04 (offerings), FE05 (learner enrollment).

## Global acceptance
- [ ] 6/6 families implemented as real screens with list/detail/state variants.
- [ ] Thin route files import feature components only.
- [ ] Money is integer minor units with an explicit currency; no floating-point arithmetic in the UI.
- [ ] Checkout never returns `paid`; no card field (PAN, CVV, token) exists in any payload.
- [ ] A quote expiry is enforced; an expired quote cannot be paid and must be re-quoted.
- [ ] Duplicate checkout is blocked.
- [ ] Refund requires a reason ≥ 8 characters and adds a ledger entry without mutating the original order.
- [ ] Commerce ledger is separate from the SaaS subscription ledger.
- [ ] Storefront visibility is not access; restricted listings require entitlement.
- [ ] Exports are queued jobs; without a worker no file is produced and the reason is stated.
- [ ] Tenant + branch isolation; no cross-tenant order or ledger row.
- [ ] Token-only styling; no raw colours/px; no hardcoded prices or plan data.
- [ ] One h1; labelled controls; loading/empty/denied/error states.
- [ ] No horizontal page overflow at 1440/1280/1024/768/390/360.
- [ ] Vitest covers quote expiry, duplicate checkout, no `paid` result, no card fields, refund reason,
      ledger separation, export pending, access denial.
- [ ] Playwright covers CO-01, CO-02, CO-05 at 1440/1024/390.
- [ ] `npm run verify`, full `npm run test:e2e`, live build (no markers), demo build (26 markers).
- [ ] Independent review PASS; evidence README truthful.

## Per family
### CO-01 storefront
Catalog with price, currency, visibility, seller, refund policy. Public vs restricted channel distinct.
A restricted listing shows the entitlement requirement and a disabled purchase action with a reason.

### CO-02 cart / checkout
Cart line, quote (id, expiry, subtotal, tax, total), reservation, pending payment. States: quote, reserved,
pending, expired. An expired quote shows the expiry and a re-quote action; the pay button is disabled with
a reason. Duplicate checkout is blocked. The result is always `pending`.

### CO-03 my orders
Order history with state pending/paid/fulfilled/refunded/expired, receipt reference and total. No
client-side payment confirmation. An empty state is explicit.

### CO-04 listings
Listing manager: draft/active/ended, price, discount window, storefront channel. A price change on an
active listing requires a reason ≥ 8 characters. Visibility ≠ access is stated.

### CO-05 orders / refunds / disputes
Operator view: order rows, refund action with reason, dispute states open/under_review/resolved,
reconciliation labelled `Commerce` vs `SaaS`. A refund never mutates the original row.

### CO-06 reports
Sales metrics (gross, refunded, net, orders) with definitions and an explicit period. Export is a queued
job; pending/ready/failed with a reason. Empty is shown as empty, never filled with sample numbers.

## Evidence required
- `docs/frontend/evidence/FE09/README.md` with per-family table, boundaries, commands/results, screenshots
  (`co-01-storefront`, `co-02-checkout`, `co-05-orders` per responsive project), limitations.
- Independent reviewer findings and verdict in `review.md`.

# FE09 dispatch — course commerce (CO-01..CO-06)

Dependencies: FE02 (billing/tenant), FE04 (offerings), FE05 (learner enrollment).

## Scope
Six families. No payment provider, card capture, tax engine or payout is connected. Tenant commerce is a
**separate ledger** from SaaS subscription billing. No client-side payment confirmation is ever shown.

## Families
| ID | Route | Deliver |
|---|---|---|
| CO-01 | `/t/[slug]/commerce` | storefront catalog + course detail, price/access/refund/seller, public/restricted channel |
| CO-02 | `/t/[slug]/commerce/checkout` | cart, quote with expiry, reservation, pending payment; quote/reserved/pending/expired |
| CO-03 | `/t/[slug]/commerce/my-orders` | order history, receipt; pending/paid/fulfilled/refunded/expired |
| CO-04 | `/t/[slug]/commerce/listings` | listing/price/discount/storefront manager; draft/active/ended |
| CO-05 | `/t/[slug]/commerce/orders` | orders/refunds/disputes/reconciliation; open/refunded/disputed/reconciled |
| CO-06 | `/t/[slug]/commerce/reports` | sales metrics + exports; ready/empty/job pending, definitions + period |

## Behavior rules
- Price is integer minor units with an explicit currency; totals are server-authoritative. The UI never
  computes a final charge.
- A quote expires; an expired quote cannot be paid and must be re-quoted. Duplicate checkout is blocked.
- Checkout ends in `pending` — never `paid`. No card fields exist in any payload (no PAN, CVV, token).
- Refund requires a reason ≥8 characters and records a ledger entry; a refund never mutates the original.
- Commerce ledger is separate from the SaaS subscription ledger; reconciliation states are distinct.
- Storefront visibility (public/restricted) is not access; a restricted course requires entitlement.
- Exports are a queued job; no file is produced without a worker.
- Sales metrics carry definitions and a period; empty is shown as empty, never filled with sample numbers.

## Tests / evidence
- Vitest: quote expiry, duplicate checkout blocked, checkout never returns paid, no card fields, refund
  reason required, ledger separation, export job pending, access denied without entitlement.
- Playwright CO-01/CO-02/CO-05 at 1440/1024/390; one h1, no overflow, screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, demo adapter only, no payment SDK, no card data anywhere.

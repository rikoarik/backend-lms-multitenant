# FE09 fixture specification — course commerce (synthetic)

Fixed clock: `2026-12-03T09:00:00+07:00`. Currency: `IDR` (integer minor units — rupiah has no minor
unit in this demo, so amounts are whole rupiah stored as integers).

## Storefront (CO-01)

| Offering | Price | Visibility | Seller | Refund |
|---|---|---|---|---|
| Data literacy basics | `0` (free) | public | Nusantara Institute | none (free) |
| Facilitation clinic | `450000` | restricted (invitation) | Nusantara Institute | 7 days before start |
| Advanced algebra | `750000` | public | Nusantara Institute | 14 days before start, 50% after |

Price and visibility are separate fields. A public listing does not grant access.

## Checkout (CO-02)

- Cart: one offering, quantity 1.
- Quote: `quote_1`, expires 2026-12-03 09:15, subtotal `750000`, tax `0`, total `750000`.
- States: `quote` → `reserved` → `pending` → `expired`.
- A quote older than the fixed clock is expired and cannot be paid.
- Checkout always ends `pending`. It never returns `paid`, and no card field (PAN/CVV/token) exists in the
  payload.

## Orders (CO-03)

| Id | Offering | State | Total | Receipt |
|---|---|---|---|---|
| `ord_001` | Advanced algebra | paid | 750000 | `rcpt_001` |
| `ord_002` | Facilitation clinic | pending | 450000 | none |
| `ord_003` | Data literacy basics | refunded | 0 | `rcpt_003` |

Order states: pending / paid / fulfilled / refunded / expired. A refund keeps the original order row and
adds a ledger entry.

## Listing manager (CO-04)

Listings: draft / active / ended. Price changes on an active listing require a reason ≥8 characters.
Storefront channel is public or restricted; restricted requires entitlement.

## Orders / refunds / disputes (CO-05)

Refund requires a reason ≥8 characters; dispute states open / under_review / resolved. Commerce ledger is
separate from the SaaS subscription ledger — reconciliation rows are labelled `Commerce` or `SaaS`.

## Reports (CO-06)

Sales metrics: gross, refunded, net, orders. Period explicit. Export is a queued job; without a worker it
stays `queued` with a reason and produces no file. Empty is shown as empty.

# FE09 evidence — course commerce (CO-01..CO-06)

Status: **FE_VERIFIED_MOCK** — implementation and focused tests pass; re-quote, entitlement, duplicate-checkout and ledger findings are fixed. Web mock only.
No payment provider, card capture, tax engine or payout is connected. Date: 2026-12-04.

## Families (6/6 implemented)

| ID | Route | Delivered |
|---|---|---|
| CO-01 | `/t/[slug]/commerce` | storefront catalog, price/currency/visibility/seller/refund, public vs restricted |
| CO-02 | `/t/[slug]/commerce/checkout` | cart, quote with expiry, requirements, pending-only submission |
| CO-03 | `/t/[slug]/commerce/my-orders` | order history pending/paid/fulfilled/refunded/expired, receipt refs |
| CO-04 | `/t/[slug]/commerce/listings` | listing manager, price edit with reason for active listings, channel |
| CO-05 | `/t/[slug]/commerce/orders` | orders, refund with reason, disputes, commerce vs SaaS reconciliation |
| CO-06 | `/t/[slug]/commerce/reports` | sales metrics with definitions + period, queued export |

## Boundaries enforced in the mock data layer

- CO-01/02/03 admit learner/buyer roles; CO-04 is owner/admin; CO-05/06 owner/admin/finance.
- Money is integer minor units (`IDR`) with a formatted label; no float arithmetic anywhere.
- No card field (PAN, CVV, token) exists in any payload — asserted by unit test.
- Checkout returns `recorded` (pending), never `paid`. The seeded `quote_1` is genuinely expired at the
  fixed clock; a real `reQuoteCheckout` action issues `quote_2`, and a duplicate submission of the
  server-resolved quote is blocked (a stale client `quoteId` is rejected).
- An expired quote blocks payment with a re-quote reason; nothing is charged.
- Refund requires a reason ≥ 8 characters, records a ledger entry and leaves the original order row intact.
- Commerce and SaaS ledgers are separate and labelled; they are never merged.
- Listing price change on an active listing requires a reason ≥ 8 characters.
- Storefront visibility is not access: `submitCheckout` refuses a restricted listing without an
  entitlement, and the default cart line is a public listing.
- Export is a queued job; without a worker no file is produced and the reason is stated.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **104 Vitest / 11 files** |
| `npm test -- features/commerce/commerce.test.tsx` | pass — **10/10** |
| `npx playwright test e2e/commerce.spec.ts --project=desktop` | pass — **4/4** |
| `npx playwright test e2e/commerce.spec.ts` (six widths) | pass — included in the full run below |
| `npm run test:e2e` | pass — **344 passed / 10 intentional skips** across six widths |
| `npm run build` | pass — no mock/demo modules |
| `npm run build:demo` | pass — 26 mock markers |

Artifact: `docs/frontend/evidence/FE00/build/artifact.sha256` (`2481aea0…`).

FE09 unit coverage (10 cases): learner allowed storefront / denied manager, integer minor units, no card
data, expired quote blocked then recovered via re-quote, duplicate blocked, restricted listing blocked,
refund reason + original preserved, ledger separation, queued export, active-listing price reason,
learner denied refund/export.

## Screenshots

`docs/frontend/evidence/FE09/screenshots/` — `co-01-storefront`, `co-02-checkout`, `co-05-orders`,
`co-06-reports`, per responsive project.

## Known limitations

- Commerce data is synthetic. Payment capture, refunds, payouts, tax and receipts remain provider
  responsibilities and are NOT_RUN.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- One defect found and fixed during the e2e pass: the CO-05 refund confirmation is held above the reload
  gate so a refetch does not discard it.

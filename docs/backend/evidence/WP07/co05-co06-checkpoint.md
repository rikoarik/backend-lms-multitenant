# WP07 / CO-05 + CO-06: staff orders, reconciliation, refunds and settlement reporting

Date: 2026-12-10. Chromium verified against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the rebuilt simulator stack
(API `127.0.0.1:18096`, live web `.next-live-wp07-tn05` on `127.0.0.1:3032`).
Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.
Money movement is the deterministic non-production simulator only.

## Contract and scope

- CO-05 (`/t/[slug]/commerce/orders`, `ScopedCommerceOrders`) reads
  `GET /tenants/{slug}/commerce/orders?scope=tenant&limit=50` for staff. Go
  grants: owner/admin/finance may read staff orders; owner/admin may read
  settlements and record refunds. Go also admits `branch_admin` to tenant-wide
  order reads although the OpenAPI role list omits it; the discrepancy is
  recorded here, and no branch filtering is claimed.
- Counts (paid / partially refunded / refunded) cover only the returned order
  window (default 20, cap 100 server-side), never tenant totals.
  `partiallyRefunded` is counted separately from completed `refunded`.
- Refunds confirm only the remaining whole-order balance against a fresh Go
  quote (`refundQuote`), bound to the expected `paymentId` and amount and
  rechecked under the order lock by Go. The client requires HTTP `201` and a
  receipt matching the full order before showing success. The server-reported
  `simulated` flag is disclosed ("no money moved"); no buyer receipt is implied.
  Line refunds and overlapping purchase access remain a separate policy question.
- CO-06 (`/t/[slug]/commerce/reports`) reads
  `GET /tenants/{slug}/commerce/settlements?limit=50`. Totals cover only the
  returned settlement window. The sales metric is labelled "Server-reported
  non-refund entries in the returned settlements" because Go sums every
  non-refund row. Live CSV export stays disabled with a reason; no export
  request is sent. True empty, role denial (`403`) and session loss remain
  distinct states. Disputes are unavailable and are disclosed, not faked.

## Evidence

| Check | Result |
| --- | --- |
| CO-05 pending/empty reads + settlement failure handling (`workspace.spec.ts:5126`) | PASS on final rerun (`pw-co05-co06-final.log`: 1 passed). Pending order and true-empty states render; abort/retry preserves orders; a settlement retryable failure does not hide orders; finance sees orders with settlement `403` and refund disabled; learner denial; ID at 390px with no document overflow (table scrolls internally); zero monitored browser writes and zero page errors. |
| CO-06 settlement snapshot (`workspace.spec.ts:5232`) | PASS on rerun after clearing disposable rate buckets (`pw-co06-final2.log`: 1 passed in 2.9s). First attempt timed out on sign-in return due to the identity rate limit (30/min/peer), recorded honestly; the rerun passed. Empty report renders, export stays disabled and no export request is sent. |
| CO-05 whole simulator refund + populated CO-06 (`commerce-refund.spec.ts:68`) | PASS (`pw-wp07-tn05-final.log`: 3 passed including branding). One `250000 IDR` simulator order refunded end-to-end in Chromium; CO-06 shows sale/refund `250000`, balance `Rp 0`, 2 settlement rows, CSV disabled, zero export requests. |
| Focused unit suites | `commerce.test.ts` + `refund-state.test.tsx` + `commerce.test.tsx` 94/94 (null/different active-tenant gate, malformed `completedAt` rejected, receipt persists across reload failure, true counts). Workspace `tsc --noEmit --skipLibCheck` EXIT 0. `npm run guard:lines` reports only 10 pre-existing resolved entries. |
| Independent review | Reviewer findings 1–7 addressed (tenant gate, receipt timestamp validation, separate `partiallyRefunded` count, CO-06 non-refund labelling, receipt persistence on reload failure, `ConfirmDialog` `aria-describedby` + pending Close disable, ID catalog entries). |

## Environment and commands

From `frontend/` with the scratch `qa-env` sourced
(`PW_BASE_URL=http://127.0.0.1:3032`, `PW_API_BASE_URL=http://127.0.0.1:18096/api/v1`,
`PW_DISPOSABLE_COMMERCE_QA=1` for the simulator spec):

```sh
../node_modules/.bin/playwright test --config playwright.live.config.ts \
  e2e-live/workspace.spec.ts -g 'CO-05|CO-06' --workers=1
../node_modules/.bin/playwright test --config playwright.live.config.ts \
  e2e-live/commerce-refund.spec.ts --workers=1
```

Logs: `$TMPDIR/opencode/s.pmLVji/logs/pw-co05-co06-final.log`,
`pw-co06-final2.log`, `pw-wp07-tn05-final.log`.

## Not verified

Real money movement, production merchant verification, disputes, commerce CSV
export, expired-order browser state, line refunds, and branch-scoped reads
remain `NOT_RUN` / out of scope. Go returns `403` for missing/expired bearer
tokens; commerce maps literal `401` separately, but real expired-session
behaviour distinct from a verified role `403` still needs its own evidence.

# WP07 / CO-03: buyer order history, pending-order slice

Date: 2026-12-09. Chromium verified empty history and one pending order against Go and disposable PostgreSQL. This is not full payment-result or receipt acceptance. No Go/OpenAPI change or gate approval.

## Contract and scope

`/t/[slug]/commerce/my-orders` uses `MyOrdersScreen` → `CO-03` → `commerceApi.orders(slug)` without `scope=tenant`. Go defaults the list to the caller. The single-order `404` rule for other buyers was inspected in code, not exercised by this test. The API has no dedicated `receiptRef`; the UI does not present the payment intent ID as a receipt. It renders `—` instead.

## Evidence

`reads buyer-scoped order history from Go` in `frontend/e2e-live/workspace.spec.ts` (original run: lines 4995–5079). The `seedCommerceListing` and `inviteCommerceLearner` fixtures spanned lines 4752–4802 at the time. The fixture created a published course, an invite-only paid offering, an active `250000 IDR` listing, and two accepted learner memberships.

| Check | Result |
| --- | --- |
| Browser sign-in return | PASS. Buyer returned to `/t/{slug}/commerce/my-orders` and saw the empty history. |
| REST checkout and list | PASS. Checkout returned 201 with an order ID. The buyer's subsequent GET confirmed that ID, `pending`, and `250000 IDR`; the peer's GET returned `[]`. Peer staff-scope returned 403; unauthenticated GET was denied. Neither denial returned `data`. |
| Buyer row | PASS. After reload, the row showed the listing title, `Pending payment`, `Rp 250.000`, and receipt `—`. The receipt limitation was shown. |
| Indonesian mobile at 390×844 | `lang=id`, title, payment status, and receipt header were present; no document-level overflow. The screenshot shows internal table scrolling and initially clipped State/Receipt columns; full mobile table usability is **NOT_RUN**. Date localization was not asserted. |
| Recovery | PASS. Aborted the first order-list read; keyboard retry got the same GET 200 and restored the localized order ID. |
| Browser observation | Zero `pageerror` events and zero non-GET/HEAD/OPTIONS requests under the direct tenant commerce API prefix. |

## Environment and review

Disposable PostgreSQL 18 cluster (`dexotic_be00_live`, canonical 31), Go API `127.0.0.1:18096`, live Next.js `.next-live-cp02` on `127.0.0.1:3032`, as in the CO-02 checkpoint. From `frontend/` with the scratch `qa-env` loaded:

```sh
../node_modules/.bin/playwright test --config playwright.live.config.ts e2e-live/workspace.spec.ts \
  -g 'reads buyer-scoped order history from Go' --workers=1
```

Retained scratch artifacts: `$TMPDIR/opencode/s.pmLVji/pw-co03/.last-run.json` (`passed`), `co03-mobile-id.png` in the test output, and `logs/web-build-co03.log`. The same test passed again on 2026-12-10 against the CO-05/06 live build (`pw-co03-rerun`, `logs/pw-co03-rerun.log`: one passed in 4.0 seconds). No first-run timing or historical guard result is claimed.

Independent review accepted the narrow pending-order proof. This checkpoint limits the mobile, retry and request-scope claims to what was asserted, and records the missing provenance rather than treating it as passed. Paid, fulfilled, refunded and expired states, provider payment confirmation, and receipt issuance remain browser **NOT_RUN**.

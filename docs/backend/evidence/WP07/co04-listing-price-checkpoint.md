# WP07 / CO-04: listing price update (live slice)

Date: 2026-12-09
Status: listing-manager price save **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as CO-01/IN-01/IN-02/AT-01/AT-02/AU-03. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`CO-04` (`/t/[slug]/commerce/listings`, `ListingsScreen` in `frontend/features/commerce/screens.tsx:326-403`) uses the registered live loader `CO-04` (`commerce.ts` `mapListings`): `GET /tenants/{tenantSlug}/commerce/products`, selected = requested id else newest (`created_at DESC`). The save action `saveListingPrice` re-reads the catalog, preserves offering/slug/title/description/status, and calls `PUT …/commerce/products/{id}` with the new `priceMinor`. No Go/OpenAPI change was needed or made: `UpdateProduct` (`service.go:254-309`) already enforces `CanManageProducts` + learning entitlement, rejects offering changes with `CodeConflict`, and replaces the price row only when amount/currency change.

Verified flow: REST fixture publishes the seeded course, creates a paid cohort offering, and one `active` product (`priceMinor: 250000`, `currency: "IDR"`) as owner. In the browser the owner signs in (return to `/t/{slug}/commerce/listings`), sees the row (`Active`/`Rp 250.000`/`Published listing`), `#listing-price` initialised to `250000`, and an enabled `Save price`. A negative price (`-100`) is refused by the live action with the validation message and **zero** browser writes. A valid save (`300000` + reason text) performs exactly one `PUT …/commerce/products/{id}` under the tenant prefix; the screen then reloads, discarding its own confirmation alert, so durable evidence is the reloaded row/input and a REST re-read: `offeringId`/slug/title/status preserved, `price: {amountMinor: 300000, currency: "IDR"}`. The reason is not stored (API has no price-change reason field) — stated on screen and not claimed.

Iterations: `pw-co04` failed because the test asserted the `Price updated to Rp 300.000` alert, but the screen calls `reload()` on `saved` (`screens.tsx:351`) which unmounts that alert; the API write had actually persisted (table already showed `Rp 300.000`). Test-only fix: assert the reloaded row, input value, exactly-one `PUT`, and REST re-read. `pw-co04b` PASS (2.8s). CO-01 was also rerun after its seller-locator tightening (`pw-co01d` PASS; its independent review had already returned PASS with two non-blocking minors, both now tidied: seller locator scoped to `seller <name>`, tracker shorthand narrowed).

Denials (REST, real Go): learner member → 403 on both `GET …/commerce/products` and `PUT …/commerce/products/{id}` (no `data`); non-member outsider → 404, no `data`; unauthenticated staff read → 401 or 403, no `data`. The learner browser loader path is therefore denied before `saveDisabledReason` matters (real Go `ListProducts` requires owner/admin); no learner browser view is claimed.

## Environment

Same disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.pmLVji`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice), delivery sink on `127.0.0.1:18443`. Owners verified via real registration + inbox verification. No existing DB touched. Web stopped and demo runtime restored after the run.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `updates a listing price from Go` (`pw-co04b`) | PASS, 1 test (2.8s). Iteration `pw-co04` failed only on the alert assertion (screen reloads away its own confirmation). Sign-in return to `/t/{slug}/commerce/listings`. |
| Browser write, exactly one | PASS. Negative-price attempt → validation message, writes `== []`. Valid save → writes `== [`PUT /api/v1/tenants/{slug}/commerce/products/{id}`]`; reloaded row `Rp 300.000`, `#listing-price == 300000`. |
| REST re-read after save | PASS. Staff list: offering/slug/title/status preserved, price `{300000, IDR}`. |
| Learner denial (REST) | PASS. List and update both 403, no `data`. |
| Outsider denial (REST) | PASS. Staff list 404, no `data`. Unauthenticated 401/403, no `data`. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Daftar produk` heading, `Harga (satuan minor)`, `Simpan harga`, `Daftar diterbitkan`, `Rp 300.000`, `scrollWidth <= 390`. Screenshot `co04-mobile-id.png`. |
| Abort/retry | PASS. First `GET …/commerce/products` aborted; `Coba lagi` retry got a real 200 (URL+status predicate), ID heading restored. |
| Page errors | PASS. `errors == []`; browser writes after reset `== []`. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on `workspace.spec.ts` + `id/commerce.ts`, and unit `lib/api/live/modules/commerce.test.ts` + `features/commerce/commerce.test.tsx` (2 files/62 tests) all PASS.

ID keys added in this slice (in `frontend/lib/i18n/catalog/id/commerce.ts`): `Save price`, `Published listing`, `Draft — not published`, the `mapListings` policy sentence, and the negative-price validation message. Browser-proven localized in the ID phase: `Simpan harga`, `Daftar diterbitkan` (plus pre-existing `Daftar produk`/`Harga (satuan minor)`). The validation message, policy sentence, and draft channel label are catalog entries not separately asserted in-browser (validation asserted EN; policy is the `PageHeader` description; `notes` render raw without `t()` per `screens.tsx:393-397` and are not claimed).

## Remaining limits

- `NOT_RUN`: browser learner view (denied at loader by real Go); draft/archived channel labels and discount cell; multi-listing selection via `?id=` (fixture has one listing, which is also newest); archived hiding; the `Price updated to …` alert contents (unmounted by reload); price-reason persistence (no API field).
- CO-02 cart/checkout, CO-03 orders, CO-05 ops/refund, CO-06 settlements/export remain separate slices.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.

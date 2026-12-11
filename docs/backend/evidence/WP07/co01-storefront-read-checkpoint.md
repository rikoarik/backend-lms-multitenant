# WP07 / CO-01: public storefront catalog (live slice)

Date: 2026-12-09
Status: storefront read **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as IN-01/IN-02/AT-01/AT-02/AU-03. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`CO-01` (`/t/[slug]/commerce`, `StorefrontScreen` in `frontend/features/commerce/screens.tsx`) uses the registered live loader `CO-01` in `frontend/lib/api/live/modules/commerce.ts`, which is session-scoped in the browser (`requireSession()` + `pickMembership()`), then reads the anonymous storefront API `GET /storefronts/{tenantSlug}/products`. No Go/OpenAPI change was needed; the Go storefront directory (`public_tenant_by_slug` projection) and active-only product listing already exist.

Verified flow: REST-first anonymous read returns the (empty) catalog for a provisioned slug and 404 with no `data` for an unknown slug. In the browser the owner signs in (return to `/t/{slug}/commerce`), sees `Storefront`, `Listings`, `Listing detail` with `Select a listing to inspect its terms.`, `Policies`, and the `Payment gateway not connected` notice, with zero browser writes to the tenant prefix. A REST fixture then publishes the seeded course, creates a paid cohort offering, and creates one `active` product (`priceMinor: 250000`, `currency: "IDR"`) plus one `draft` product as owner. The anonymous storefront returns only the active product; the staff catalog (`GET /tenants/{slug}/commerce/products`) returns both. After reload the browser shows the active title, `Buy this course`, `Rp 250.000`, `Public catalog`, the tenant name as seller, the refund-terms sentence, the purchase-blocked reason (`Purchase cannot complete: no payment provider is selected …`), the `Public` badge, and the `Price` detail label; the draft title is absent.

Denials: a learner member gets 403 on the staff catalog (no `data`) but 200 on the anonymous storefront with only the active product; a non-member outsider gets 404 on the staff catalog (no `data`). The anonymous storefront REST itself returns 200 unauthenticated by design, so no 401/403 is asserted there; unauthenticated browser access is proven by the sign-in redirect above.

Iterations: `pw-co01` failed only on a strict-mode title locator (the active title appears in both the listing row and the detail heading); fixed with `.first()`. `pw-co01b` failed only on the price strict-mode locator (`Rp 250.000` appears in both the listing meta and the detail `<dd>`); fixed with `.first()`. `pw-co01c` PASS. No product code changed for those failures.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice), delivery sink on `127.0.0.1:18443`. Owners verified via real registration + inbox verification. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads the public storefront catalog from Go` (`pw-co01c`) | PASS, 1 test (2.7s). Iterations: `pw-co01`/`pw-co01b` failed only on strict-mode locators (title, price). Sign-in return to `/t/{slug}/commerce`. |
| Anonymous empty catalog (REST) | PASS. 200, `tenant: {slug, name}`, `products: []`; unknown slug → 404, no `data`. |
| Empty browser state (EN) | PASS. `Storefront`/`Listings`/`Listing detail`/`Select a listing to inspect its terms.`/`Policies`/`Payment gateway not connected` visible; tenant-prefix writes `== []`. |
| Populated active-only catalog (REST + browser) | PASS. Anonymous storefront ids `== [activeId]` (draft hidden, slug/title/status/price asserted); staff list contains both ids. Browser shows title, description, `Rp 250.000`, `Public catalog`, seller name, refund-terms sentence, purchase-blocked reason, `Public`, `Price`; draft title count 0. |
| Learner staff denial (REST) | PASS. Staff catalog → 403, no `data`; anonymous storefront still 200 with only the active product. |
| Outsider staff denial (REST) | PASS. Staff catalog → 404, no `data`. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Etalase` (exact), `Daftar produk`, `Katalog publik`, `Gerbang pembayaran belum terhubung`, `Harga`, `Visibilitas`, `Ketentuan pengembalian dana tidak diterbitkan di etalase.`, `scrollWidth <= 390`. Screenshot `co01-mobile-id.png`. |
| Abort/retry | PASS. First `GET /storefronts/{slug}/products` aborted (`times: 1`); `Coba lagi` retry got a real 200 (URL+status predicate), `Etalase` heading restored. |
| Page errors | PASS. `errors == []`; tenant-prefix browser writes `== []` throughout. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on `workspace.spec.ts` + `id/commerce.ts`, and unit `lib/api/live/modules/commerce.test.ts` + `features/commerce/commerce.test.tsx` (2 files/62 tests) all PASS.

ID keys added in this slice (in `frontend/lib/i18n/catalog/id/commerce.ts`): `Public catalog`, `Refund terms are not published on the storefront.`, `Payment gateway not connected`, the gateway-notice description, the three loader policy strings, the purchase-blocked reason, and `No description was published for this listing.` Only the strings asserted in the ID phase above (`Katalog publik`, `Gerbang pembayaran belum terhubung`, the refund-terms sentence, plus pre-existing `Etalase`/`Daftar produk`/`Harga`/`Visibilitas`) are claimed as browser-proven localized; the remaining new keys are catalog entries not separately asserted in-browser.

## Remaining limits

- `NOT_RUN`: the public `/s/[slug]` route unauthenticated (this slice proves the session-scoped `/t/[slug]/commerce` browser path plus the anonymous REST read directly); checkout/cart/order/refund flows (separate CO slices); product selection via `?id=` (loader picks first product when no id is given); archived-product hiding (only draft hiding is proven).
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.

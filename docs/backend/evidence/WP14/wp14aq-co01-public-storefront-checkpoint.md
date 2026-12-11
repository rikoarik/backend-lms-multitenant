# WP14-AQ — CO-01 public storefront (`/s/{slug}`) live proof

Date: 2026-12-10. Live Chromium proof of the public storefront route
(`/s/{slug}`, `StorefrontScreen`), against Go and disposable PostgreSQL
(canonical migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`). Served bundle
`BUILD_ID=bmpfRhSaMt9TrwKHS-SOv`. No G0–G5 gate is approved by this record.

## Gap found and fixed (frontend only, no Go/OpenAPI/migration change)

`/s/{slug}` rendered `StorefrontScreen` with no query, so `useScreenData`
resolved the tenant from the signed-in session. Anonymous visitors were
denied before the catalog read (`requireSession` → unavailable) and
signed-in visitors from other workspaces were scoped to their own tenant.
The Go endpoint was already anonymous (`GET /storefronts/{slug}/products`,
no bearer).

Fix:
- `frontend/lib/api/live/modules/commerce.ts` — CO-01 loader: when
  `tenantSlug` is present it always reads the anonymous catalog; session +
  membership are used only when they match that slug, otherwise the payload
  carries a visitor scope (`roleLabel: "Visitor"`, neutral preset/lifecycle
  defaults, all grants false). No-tenantSlug path keeps the previous
  membership-scoped behavior and still fails closed without a session.
- `frontend/features/commerce/screens.tsx` — `StorefrontScreen` reads
  `useParams().slug` + `usePathname()`; on `/s/*` (live mode) it loads CO-01
  in `public` scope with `{ tenantSlug: slug }`. Demo mode unchanged.
- `frontend/lib/api/live/modules/commerce.test.ts` — two new cases:
  anonymous slug read (single unauthenticated call, Visitor scope, no
  grants) and signed-in non-member slug (Visitor scope).

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST: school tenant (learning plan), published course,
paid cohort offering, one active listing (`Paid Course …`, IDR 250000) and
one draft listing.

- **REST:** anonymous catalog 200 lists only the active product; unknown
  slug 404 `storefront not found`; staff catalog 200 lists active+draft.
- **UI (anonymous):** `/s/{slug}` renders without sign-in redirect — heading
  "Storefront", Visitor scope, active title/description/`Rp 250.000`,
  `Payment gateway not connected` notice, draft title absent; reload
  durable; zero writes.
- **UI (unknown slug):** verbatim `storefront not found`, no Storefront
  heading, no invented tenant.
- **ID locale:** 390px `lang=id`, heading `Etalase`, active listing visible,
  `scrollWidth ≤ 390`. Zero page errors in every test.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suite | `commerce.test.ts` **79/79 PASS** (2 new anonymous cases). |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy (953, 954, 994, 995, 1040, 1080, 1764). |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`public-storefront.spec.ts`, new) | **4/4 PASS** on served `BUILD_ID=bmpfRhSaMt9TrwKHS-SOv`. |
| Regression (Chromium) | `workspace.spec.ts` "reads the public storefront catalog from Go" **1/1 PASS** isolated. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- No payment provider is selected; the listing action reason
  (`Purchase cannot complete: no payment provider is selected…`) is shown
  verbatim and nothing is charged. Real checkout remains provider-blocked.
- Refund terms and entitlement requirements are not in the anonymous
  response; shown as not published.
- Tenant-route CO-01 (signed-in, `/t/{slug}/commerce`) behavior is unchanged
  and remains covered by the workspace storefront test.

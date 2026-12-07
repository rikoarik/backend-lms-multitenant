# Functional audit evidence (2026-12-04)

Mission: frontend-only functional audit & completion over FE00–FE13. No backend, BFF, Flutter,
deployment, redesign, or G0–G5 change. Baseline specifications byte-identical (`npm run baseline:check` OK).

## Verified commands (final tree)

| Gate | Command | Result |
|---|---|---|
| Baseline | `npm run baseline:check` | OK — 8 specifications unchanged |
| Tokens | `npm run guard:tokens` | OK — no raw visual values outside token sources |
| Architecture | `npm run guard:architecture` | OK — no BFF, fixture leakage, cross-feature imports, DB/provider code |
| Routes | `npm run guard:routes` | OK — 96 unique families, thin pages, shell layouts |
| Static | `npm run verify:static` (baseline + tokens + guards + typecheck + lint) | exit 0 |
| Unit | `npm run verify` (incl. vitest) | exit 0 — **162 Vitest / 15 files** |
| Live build | `NEXT_DIST_DIR=.next-live npm run build` | exit 0 — no mock/demo modules |
| Demo build | `NEXT_DIST_DIR=.next-final npm run build:demo` | exit 0 — 6 mock markers |
| Matrix/traceability | `node tools/report-matrix.mjs && node tools/report-traceability.mjs` | 96 families, 31 FR IDs, 0 uncovered |
| Independent review | read-only review of all landed diffs (12 items) | **PASS 12/12**; 3 low findings applied + re-verified |

## Six-width Playwright (per viewport; single all-widths command exceeds the execution timeout — same strategy as the FE13 baseline evidence)

| Width | Command | Result |
|---|---|---|
| desktop 1440 | `npx playwright test --project=desktop` | **96 passed / 1 intentional skip / EXIT:0** |
| wide 1280 | `npx playwright test --project=wide` | **94 passed / 3 intentional skips / EXIT:0** |
| tablet 1024 | `npx playwright test --project=tablet` | **94 passed / 3 intentional skips / EXIT:0** |
| tabletPortrait 768 | `npx playwright test --project=tabletPortrait` | **94 passed / 3 intentional skips / EXIT:0** |
| small 360 | `npx playwright test --project=small` | **94 passed / 3 intentional skips / EXIT:0** |
| mobile 390 | `npx playwright test --project=mobile` | **95 passed / 2 intentional skips / EXIT:0** |
| **Total** | | **567 passed / 15 skipped / 0 failed** |

All skips are intentional viewport guards named in the specs (desktop-only sidebar rail +
96-route register audit runs once; mobile drawer check runs at phone width).
Raw per-viewport runner logs: `/tmp/lms-desktop-e2e2.log`, `/tmp/lms-widths.log`, `/tmp/lms-widths-final.log`
(session-scoped; the tree was frozen for every run — `apps/web/e2e/tenant.spec.ts` 15:17,
`MembersScreen.tsx` 15:04).

## Fixed in this mission (all retested)

- **FE02** — `ErrorState` retry gated to retryable codes (`timeout`/`offline`/`error`) + `headingLevel="h1"`
  variant (all 11 TN screens); accent reset button + neutral empty badge; white-label badge derived from
  `configDisabledReason`; read-only member detail dialog; shared `ScrollableRegion` keyboard regions.
- **FE10** — `lib/config/school-roles.ts` single source (nav + ports); HE nav roles; teach-mode
  school/HE links; term/class/offering pickers; per-row report-card guard; honest organization-wide
  branch-scope notice; `aria-invalid` bindings; all-10-family Playwright coverage (18/18 desktop).
- **FE12** — export idempotency `${id}:${format}` + "already queued" state; saved-view/template
  read-only previews; `aria-invalid` bindings. FE11/CP-CM `aria-invalid` bindings landed alongside.
- **Spec repairs (runner-owned, zero product change)** — one stale dialog expectation (review renamed
  the confirm action to Close) and one responsive assertion (member table is intentionally replaced by
  cards ≤767px; the spec now asserts the cards variant). Both re-verified green on their widths.

## Classified not-FE-executable (matrix + known-partials)

- FE11 private-space membership + static team → **BACKEND_DEPENDENT** (no fake enforcement added).
- FE07 live-room gate + provider allowlist → **BACKEND/EXTERNAL_PROVIDER_DEPENDENT**.
- FE12 drill-down rows, LV-01 create/manage, CO-01 slug resolution → **BACKEND/SPEC-dependent**.
- Scenario-harness extension beyond reads (B7), AI component-rendered tests (C4, Low) → registered,
  not FE-blocking.

## Honest limits (unchanged)

No backend, provider, payment, AI, live-media, identity, webhook-delivery, export-worker, PDF,
deployment, production-security, RLS, or compliance verification. Evidence class FE_VERIFIED_MOCK /
PARTIAL; G0–G5 unchanged.

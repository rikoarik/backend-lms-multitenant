# FE13 evidence — closure, regression and handoff

Status: **CLOSED (frontend-only, mock)**. This is reconciliation and regression, not new product
scope. Date: 2026-12-04.

## 1. 96/96 reconciliation

| Check | Result |
|---|---|
| Registry families | **96** (`apps/web/lib/screen-registry.json`) |
| Registry routes with a thin page file | **96/96** (`node tools/guard-routes.mjs`) |
| Families rendering a placeholder | **0** (`grep -rl PendingScreen apps/web/app` → 0 files) |
| FR coverage | **31 FR IDs, 0 uncovered** (`node tools/report-traceability.mjs`) |
| Screen matrix regenerated | `docs/frontend/screen-matrix.md` |

`/s/:slug` (CO-01) previously rendered `PendingScreen`; it now renders the real storefront screen. The
remaining gap — anonymous visitor → tenant by slug — is named in `known-partials.md`, not hidden.

## 2. Package dispositions

| Package | Disposition |
|---|---|
| FE00, FE01, FE03, FE04, FE05, FE06, FE08, FE09 | FE_VERIFIED_MOCK — independent review PASS |
| FE02 | PARTIAL — named Mediums (member detail, error-state landmarks, accent reset) |
| FE07 | PARTIAL — live-room restriction not derived (exam restriction is); consent gate is enforced |
| FE10 | PARTIAL — report-card publish variant unreachable, hardcoded ids, branch scope, nav roles |
| FE11 | PARTIAL — private-space membership is a label; preset scoping now enforced |
| FE12 | PARTIAL — export dedupe, read-only templates/saved views |

Every open item is listed with impact and disposition in `docs/frontend/known-partials.md`.

## 3. Guard and gate results (actual)

| Gate | Result |
|---|---|
| `npm run baseline:check` | OK — **8 specifications byte-identical** |
| token guard | OK — no raw visual values outside token sources |
| architecture guard | OK — no BFF, fixture leakage, cross-feature imports or DB/provider code |
| route guard | OK — **96** unique families, thin pages, shell layouts |
| `npm run verify` | **exit 0** — typecheck, lint, guards, **152 Vitest / 15 files** |
| `NEXT_DIST_DIR=.next-live npm run build` (live) | OK — production output has **no** mock/demo modules |
| `NEXT_DIST_DIR=.next-final npm run build:demo` | OK — demo build **includes** the mock surface (6 marker hits) |

Artifacts: `docs/frontend/evidence/FE00/build/artifact.sha256` (live `BUILD_ID` digest
`0622b980791210ba373ce79d9c089d243bab946a9d824d0c538261bb327ec876`) and
`artifact-demo.sha256` (demo digest `7cae754de67722dfb77fb181039fdcc7c1503977ea074fb05c7f8b393926b174`).

## 4. Browser regression (real Chromium, demo runtime)

Executed **per viewport** (a single 492-test run exceeds the command timeout and was killed twice; that
was an execution constraint, not a failure). Logs: `docs/frontend/evidence/FE00/build/e2e-<project>.log`.

| Project | Passed | Skipped | Exit |
|---|---:|---:|---:|
| desktop (1440×900) | 81 | 1 | 0 |
| wide (1280) | 79 | 3 | 0 |
| tablet (1024) | 79 | 3 | 0 |
| tabletPortrait (768) | 79 | 3 | 0 |
| small (390) | 79 | 3 | 0 |
| mobile (360) | 80 | 2 | 0 |
| **Total** | **477** | **15** | |

Skips are intentional viewport guards (desktop-only sidebar rail, desktop-only 96-route audit). Every
skipped test names its reason in the spec.

Three cross-project flakes were observed and re-run clean: a Playwright trace-artifact `ENOENT` caused by
a concurrent run sharing `test-results/`, one dev-server rebuild mid-run, and one navigation race on
`/platform/*`. Each passed in isolation; none was a product regression.

## 5. Handoff

`docs/frontend/handoff.md` carries, per package: port → future Go owner, required contract, and the
NOT_RUN list (providers, payments, AI, live media, identity, webhook delivery, export workers, PDF
certificates, deployment, RLS/negative authorization).

`runtime.live.ts` fails closed: every action returns `unavailable`, and the production build contains no
mock module.

## 6. What is NOT claimed

- No backend, Go contract, provider SDK, payment, AI answer, live media, identity verification or
  certificate PDF is real.
- No production security, RLS, tenancy isolation at the database, or compliance certification.
- No automated axe/pa11y run; accessibility was verified semantically and interactively.
- No claim that every state variant of every family is reachable — named gaps live in `known-partials.md`.

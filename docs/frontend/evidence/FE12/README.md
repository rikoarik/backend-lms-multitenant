# FE12 evidence — reporting, integrations & automation (RP-01..RP-02, IN-01..IN-02, AT-01..AT-02)

Status: **REVIEW → fixes applied** — independent review returned FIX_REQUIRED (6 blockers); all six are
addressed below and the package is re-verified. Web mock only. No export worker, webhook delivery,
outbound HTTP or provider SDK is connected. Date: 2026-12-04.

## Families (6/6 implemented)

| ID | Route | Delivered |
|---|---|---|
| RP-01 | `/t/[slug]/reports` | report catalog with explicit definitions, period/scope, `null` ≠ zero, branch-scoped values |
| RP-02 | `/t/[slug]/reports/exports` | export jobs, queued state, options from the catalog, no fabricated file or expiry |
| IN-01 | `/t/[slug]/integrations` | credentials (configured/missing only), webhook endpoints, delivery log, retry disabled |
| IN-02 | `/t/[slug]/integrations/imports` | CSV column mapping, validation errors/warnings, import job status |
| AT-01 | `/t/[slug]/automation` | automation rules, enabled/paused, reason required, "no worker" notice |
| AT-02 | `/t/[slug]/automation/runs` | run history, failing step, retry disabled, no delivery claimed |

## Review blockers and their resolution

| Blocker | Resolution |
|---|---|
| H1 branch scope was display-only | Each branch now has its own measurements (`BRANCH_MEASUREMENTS`) and the saved-view label follows the scope. A unit test asserts the single-branch value differs from the tenant-wide `68.4%` and that the note names the branch. |
| H2 export/automation state leaked across tenants and branches | `store.reporting` is keyed `tenantId:branchId`; a job queued for Jakarta is absent in Bandung and returns when the branch is switched back (unit test). |
| H3 webhooks claimed delivery and leaked a secret fragment | Delivery rows are `not_attempted`/`skipped` with explicit "no worker" detail; `lastDeliveryAt` is `null` for every endpoint; `signing` is `{ state }` only — the `masked` field and the fragment are gone, and the test asserts the whole surface contains no bullet/hex fragment. |
| H4 IN-02 was a misroute and "6/6" was inaccurate | IN-01 now carries the webhook/log/retry surface as the registry defines; IN-02 is the real mapping/validation/job-status family at `/integrations/imports`. |
| H5 exports invented a produced file | The `expired` row and the `expiresAt` on queued jobs are gone; `ExportJobState` no longer has `expired`; every queued job shows "No file yet". |
| Tests could not fail on the core claims | New unit tests for branch scope, branch isolation, no fabricated expiry, catalog-derived export options, credential/secret shape, delivery non-claim, and the IN-02 payload. E2E now asserts the jobs card contains no `a[href]`, that "Expired" is absent, and that no delivery is shown. |

Mediums also fixed: the stale "Selected: …" note (now derived from the selected definition), hardcoded
report ids/formats/rule id (all come from the payload), the dropped AT-01 notice (now rendered), and
disabled controls use `disabledReason` instead of `title`.

## Boundaries enforced in the mock data layer

- A report definition states metric, aggregation, period, scope and exclusions; a missing value renders
  as "Not measured", never zero, and a branch scope returns genuinely branch-scoped values.
- Exports are queued jobs. No worker is connected, so no file, link or expiry exists.
- Credentials are never returned — only `configured`/`missing`. No fragment of any secret is exposed.
- No delivery is attempted or claimed; retry is disabled with a stated reason.
- Import mapping is explicit, validation errors block a file, warnings do not, and nothing is written.
- Enabling or pausing a rule requires a reason ≥ 8 characters.
- A failed run names its failing step; no run detail claims a delivered notification.
- Reporting state is scoped per tenant and branch; no cross-tenant aggregate is returned.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **152 Vitest / 15 files** |
| `npm test -- features/reporting/reporting.test.tsx` | pass — **14/14** |
| `npx playwright test e2e/reporting.spec.ts --project=desktop` | pass — **6/6** |
| full suite per project | desktop 81 passed / 1 skip; wide 79 / 3; tablet 79 / 3; tabletPortrait 79 / 3; small 79 / 3; mobile — see `docs/frontend/evidence/FE00/build/e2e-*.log` |

## Screenshots

`docs/frontend/evidence/FE12/screenshots/` — `rp-01-reports`, `rp-02-exports`, `in-01-integrations`,
`in-02-imports`, `at-01-automation`, `at-02-runs`, per responsive project.

## Known limitations

- Reporting/automation data is synthetic. Export workers, webhook delivery, outbound HTTP and provider
  verification are NOT_RUN.
- Templates and saved views remain read-only lists with no picker or preview control (registered).
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.

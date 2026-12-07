# FE03 dispatch brief (platform superadmin)

Worker: implement FE03 only. Read `docs/frontend/plans/FE03.md`, `FE03-data.md`, `FE03-fixtures.md`,
`FE03-acceptance.md`, `worker-brief.md`, plus `AGENTS.md`, `ORCHESTRATION.md`, `FRONTEND-PLAN.md`,
`DESIGN.md` §5.3/§5.4/§5.10, `app-flow.md` (platform routes, J12/J14, support access).

## Scope (9 families, all placeholders today)

`/platform/overview`, `/tenants`, `/plans`, `/modules`, `/billing`, `/usage`, `/support`,
`/white-label`, `/settings`.

## Data layer

- New `apps/web/mocks/platform.ts` with marker `SYNTHETIC_FE03_FIXTURE` and the fixtures in
  `FE03-fixtures.md` (6 tenants, 3 plans, module graph, reconciliation rows, usage/health, cases,
  white-label queue, settings groups).
- Add `PL-01..PL-09` to `ScreenPayloads` and a `PlatformPayloadMap`; reuse `MetricVM`, `TableVM`,
  `ChartVM`, `TimelineEventVM`, `StatusTone`.
- Adapter: add the nine data cases and a `requestPlatformChange` action discriminated union
  (`support_access | suspend | resume | plan_publish | white_label_build | provider_verify`).
  Support access must reject a missing case/reason/scope/expiry; suspend/resume must return
  `requires_reauth` and never execute; provider verify must be `blocked` (no secrets).
- Gate: platform routes require `session.user.platformAccess`; support role is read-only outside PL-07.
  Enforce in the adapter with a typed `denied` error and cover it with a test.

## UI requirements

- Neutral platform branding (no tenant accent), distinct nav group, platform breadcrumb.
- PL-01: 4 defined metrics, alerts, service health, tenant excerpt; degraded states real.
- PL-02: tenant table + detail; suspend/resume confirmation with reason, consequence copy, re-auth;
  support-access request/approve/expire/exit with persistent banner.
- PL-03: plan versions, entitlement diff preview, effective date; publish needs confirmation.
- PL-04: module catalog, dependencies/dependents, tenant usage, activation impact.
- PL-05: invoice/payment reconciliation, pending vs verified, separate from course commerce.
- PL-06: usage per tenant/service, AI/media cost labelled **estimated**, null ≠ zero, incidents.
- PL-07: case queue/detail, restricted access workflow, platform audit.
- PL-08: request/build/release queue, store-approval disclaimer.
- PL-09: config groups, provider/security states, secrets never rendered.

## Tests

- Unit: lifecycle tone, support validation, plan diff, module dependency closure, secret masking,
  platform-access denial.
- Playwright `e2e/platform.spec.ts`: PL-01, PL-02 (support access), PL-05, PL-07 at 1440 and 390;
  screenshots to `docs/frontend/evidence/FE03/screenshots/`.
- No page-level horizontal overflow; exactly one `h1`; labelled controls.

## Do not

Touch FE00–FE02 features/evidence, baseline specs, tokens, or other packages' routes. No provider SDKs,
no secrets, no real lifecycle mutation. Do not claim FE_VERIFIED_MOCK.

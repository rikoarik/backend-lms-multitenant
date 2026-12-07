# FE03 evidence — platform superadmin (PL-01..PL-09)

Status: **FE_VERIFIED_MOCK** — independent review PASS (focused re-check 2). M1–M4 fixed and test-backed; platform e2e 24/24. Web mock only; no
production, gate, backend or provider claim. Date: 2026-12-04.

## Families (9/9 implemented)

| ID | Route | Delivered |
|---|---|---|
| PL-01 | `/platform/overview` | lifecycle summary, 4 defined metrics, operational alerts, service health with degraded scope, tenant excerpt |
| PL-02 | `/platform/tenants` | tenant table/detail, masked owner email, suspend/resume dialog (reason + slug confirmation + consequences + re-auth), scoped support panel |
| PL-03 | `/platform/plans` | plan versions, entitlement diff, effective-date rule, publish requirements and blocked publish |
| PL-04 | `/platform/modules` | first-party catalog, enabled/available/locked, dependencies/dependents, tenant usage, activation policy |
| PL-05 | `/platform/billing` | reconciliation table, pending vs verified vs refunded, separate-ledger copy, disputes, no card data, disabled export |
| PL-06 | `/platform/usage` | per-tenant usage, null ≠ zero, estimated cost signals, service health, incidents |
| PL-07 | `/platform/support` | case queue/detail, scoped support request/approve/exit, platform audit, boundaries |
| PL-08 | `/platform/white-label` | request/build/release queue, eleven-stage status, store-approval disclaimer, disabled build |
| PL-09 | `/platform/settings` | config groups, configured/missing/expired/degraded states, masked secrets only, rotation/verification disabled with reasons |

## Boundaries enforced in the mock data layer

- Platform routes require `session.user.platformAccess`; a tenant-only account gets a typed `denied`.
- Support role is read-only outside the support case queue; lifecycle/plan/build/provider changes and
  support approval are denied.
- No tenant-private grades, messages, media or AI content is included; owner email requires an active member-directory (`members_read`) grant;
  settings or billing grants never reveal it.
- Support access requires case, reason, scope and a 2/4/8-hour expiry; approval activates it; exit ends
  it; an expired grant is never shown as active. Self-approval is blocked (requester recorded), audit
  events are appended on request/approve/exit, and owner email requires a member-directory grant.
- Suspend/resume returns `requires_reauth` and changes nothing; confirmation requires reason ≥8 chars
  and the tenant slug.
- No credential value is ever returned — only `configured/missing` and a masked placeholder.
- Cost signals are labelled **estimated**; they never replace verified invoices.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specs unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **56 Vitest** (6 files) |
| `npm run test:e2e` | pass — **206 passed / 10 expected skips** across 1440/1280/1024/768/390/360 |
| `npm run build` + `check-prod-build.mjs` | pass — no mock/demo modules |
| `npm run build:demo` + `--demo` | pass — 26 mock markers |
| artifact hash | `docs/frontend/evidence/FE00/build/artifact.sha256` |

Platform e2e covers PL-01, PL-02 lifecycle, PL-02/PL-07 support access, PL-05 at all six widths.

## Screenshots

`docs/frontend/evidence/FE03/screenshots/` — `pl-01-overview`, `pl-02-tenants`, `pl-05-billing`,
`pl-07-support`, each per responsive project.

## Known limitations

- Platform data is synthetic; lifecycle, plans, billing, support approval and white-label builds are
  simulated or disabled. No provider, tenant mutation or store approval occurs.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- Named PARTIAL: screen-body rendering/a11y was not re-inspected in the focused check; PL-03/04/06/08/09
  lack dedicated screenshots; lifecycle validation errors render in the page alert behind the dialog.
- FE04 ports were briefly fail-closed stubs while its Worker runs; final build evidence is refreshed after FE04.
- Some deeper states (provider outage, plan publish success path, full white-label release lifecycle)
  are represented by static/blocked states rather than a full transition matrix.
- Backend, payment, identity, provider and deployment verification: NOT_RUN.

# WP14-I — PL-01 platform overview (read-only aggregates)

Date: 2026-12-10. Live Chromium proof of the already-wired platform overview
against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
Read-only: no tenant lifecycle action is executed from this screen.

## What was already wired (no slice change)

- Go: `GET /platform/tenants` (entitlements `ListTenants`, returns only
  `TenantRef{ID,Name,Slug}` — capitalized JSON keys preserved by the client)
  and `GET /platform/security-incidents` (privacy, list capped 100),
  both behind `httpauth.PlatformPolicy`. `POST /platform/security-incidents`
  (`NormalizeIncident`: title ≤200, severity `low|medium|high|critical`,
  summary ≤5000) creates an `open` incident audited to the operator.
- Frontend loader (`tenant.ts` PL-01): tenant count = returned tenant refs;
  incident counts split by server state (`open|contained|resolved`);
  alerts = open+contained incidents with humanized severity/state and
  created-date due; tenant table renders name/slug with lifecycle/plan as
  `—` (not exposed); `lifecycleSummary: []`, `services: []`, `tenants: []`
  explicitly empty; grants fail closed (`platformOperatorAccess`, read-only
  reason "no platform role").
- Screen: `PlatformOverviewScreen.tsx` at `/platform/overview`.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (PL-01 live tenant/incident counting, empty lifecycle/services, fail-closed grants). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (672 files, 3115 legacy lines over 120)` EXIT 0. |
| Chromium (`platform-overview.spec.ts`, new) | **2/2 PASS** on final build: (1) provisioned tenant (201) + operator incident `POST …/security-incidents` 201 (`high`/`open`) → REST tenants contains our ref `{Name,Slug}` with only ID/Name/Slug keys, incidents contains our row verbatim; non-operator owner token 403 on both reads; operator UI `/platform/overview` shows the incident title alert, tenant name and slug, honest-empty lifecycle/health note, zero page errors. (2) ID locale (`lms.locale=id`) at 390px with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `platform-overview` (2) + `platform-settings` (2) + `platform-support` (2) + `platform-white-label` (2) + `branding` (2) + `account` (1) **11/11 PASS** on the same build. |
| Runtime | Restored to `// mode: demo`; serving bundle remains the live-built `qshgrH6NwjUymbcGj6ezJ` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Tenant lifecycle (suspend/resume), service health, plan/MRR/usage
  projections have no endpoint; the overview computes no lifecycle/health
  summary and fabricates none.
- Non-operator browser denial is Go-enforced (`PlatformPolicy`) and
  REST-proven (owner token 403 on both reads); the non-operator browser
  path remains `NOT_RUN` (proof targets the allowlisted operator UI).
- No Go/OpenAPI/migration change in this slice.

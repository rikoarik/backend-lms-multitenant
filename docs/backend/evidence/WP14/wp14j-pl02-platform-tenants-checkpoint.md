# WP14-J — PL-02 platform tenants (safe refs only)

Date: 2026-12-10. Live Chromium proof of the already-wired platform tenants
surface against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
Read-only: no tenant lifecycle action is executed from this screen.

## What was already wired (no slice change)

- Go: `GET /platform/tenants` (entitlements `ListTenants`) behind
  `httpauth.PlatformPolicy`; returns only `TenantRef{ID,Name,Slug}`
  (capitalized JSON keys preserved by the client). No lifecycle, plan,
  owner, seats, or usage is exposed.
- Frontend loader (`tenant.ts` PL-02): table renders name/slug/id with
  lifecycle/plan/owner as `—`; `tenants: []` (no `PlatformTenantVM` can be
  built), `detail: null`; filters list only `all`; lifecycle suspend/resume
  and support-grant reasons state that no endpoint exists; grants fail
  closed (`platformOperatorAccess`).
- Screen: `PlatformTenantsScreen.tsx` at `/platform/tenants`; for the
  allowlist operator (`platformOperatorAccess` role is not
  `platform_admin` in the tenant payload) the read-only role alert renders
  and no `Request access` control is shown. Search narrows rendered rows
  client-side without widening access.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (PL-02 safe-ref mapping, em-dash unknowns, empty tenants/detail). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (673 files, 3115 legacy lines over 120)` EXIT 0 (after shortening one over-length spec title). |
| Chromium (`platform-tenants.spec.ts`, new) | **2/2 PASS** on final build: (1) provisioned tenant (201) → REST ref keys exactly `[ID,Name,Slug]`, non-operator owner 403; operator UI lists name/slug/id, `—` cells present, owner email absent from page, detail honestly unselected (`Select a tenant…`), `Owner email is never unmasked…` note visible, read-only platform role shown with zero `Request access` buttons, search narrows to our ref then to none, zero page errors. First run failed on assuming the support panel renders a disabled `Request access` button for the allowlist operator — it renders the read-only role alert instead; spec corrected, no product change. (2) ID locale at 390px with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | Combined `platform-tenants` (2) + `platform-overview` (2) + `platform-settings` (2) + `platform-support` (2) + `platform-white-label` (2) + `branding` (2) + `account` (1): 11 passed, 2 failed on sign-in `429` (rate limit) in `platform-white-label`; isolated rerun after clearing `identity_rate_limits` on the disposable DB: **2/2 PASS**. Effective 13/13. Limiter not weakened. |
| Runtime | Restored to `// mode: demo`; serving bundle remains the live-built `qshgrH6NwjUymbcGj6ezJ` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Tenant lifecycle suspend/resume, plan/owner/seats/usage projections, and
  scoped support grants have no endpoint; the console executes none and
  fabricates none.
- Non-operator browser denial is Go-enforced (`PlatformPolicy`) and
  REST-proven (owner token 403); the non-operator browser path remains
  `NOT_RUN`.
- No Go/OpenAPI/migration change in this slice.

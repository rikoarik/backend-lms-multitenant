# WP14-L — PL-03 platform plans + PL-04 platform modules

Date: 2026-12-10. Live Chromium proof of the two remaining wired platform
consoles against Go and disposable PostgreSQL (`dexotic_be00_live`,
canonical migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
PL-03 publishes a plan version (new subscriptions only, per Go rules);
PL-04 remains read-only at catalog level.

## What was already wired (no slice change)

### PL-03 plans (`runtime.live.ts` PL-03, `PlatformPlansScreen.tsx`)

- Go (entitlements, behind `PlatformPolicy`): `GET/POST /platform/plans`,
  `PUT /platform/plans/{planId}`, `POST /platform/plans/{planId}/publish`.
  Draft validation (`domain/plan.go Validate`): plan key pattern, name
  required, currency ISO-3, at least one module, dependency-closed module
  selection, unique valid limits. Publish (`ValidatePublish`) additionally
  requires draft status and a non-past effective time; published rows are
  immutable (conflict on republish/edit).
- Loader maps rows verbatim (status label, money note in minor units,
  limits, modules); publish action port calls the real publish endpoint
  (`400|409 → validation_error`, `403 → blocked`, `401 → requires_reauth`).
- Screen lists versions, computes the entitlement diff client-side for
  preview only, and publishes through a confirm dialog.

### PL-04 modules (`runtime.live.ts` PL-04, `PlatformModulesScreen.tsx`)

- Go: `GET /platform/modules` (definitions + dependents + tenant refs +
  summary counts) and `PUT /platform/modules/{moduleKey}` upsert,
  behind `PlatformPolicy`. Graph validation rejects unknown/self/cyclic
  dependencies; modules frozen into published plans keep key/core/status/
  dependency edges.
- Loader maps definitions, derives per-tenant usage from the returned
  tenant refs, and keeps activation honestly disabled ("managed per
  tenant" through tenant routes, not this catalog screen).
- Screen renders module cards, dependency closure/impact review, summary
  badges and tenant usage.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (PL-03 draft/published mapping, publish-blocked reasons; PL-04 module mapping, dependency impact, disabled activation). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (677 files, 3115 legacy lines over 120)` EXIT 0. |
| Chromium (`platform-plans.spec.ts`, new) | **2/2 PASS**: operator creates draft via REST (201, future effective time, `learners` limit 100, modules `[learning]`); REST lists it `draft`; non-operator owner 403 on plan read and create; operator UI `/platform/plans` shows the draft row, selects it as diff target `To` (`#plan-to` combobox), confirms publish with a reason; REST poll reaches `published`, table row shows Published; API republish refused 409; ID locale 390px `scrollWidth ≤ 390`; zero page errors. |
| Chromium (`platform-modules.spec.ts`, new) | **2/2 PASS** after a spec-only fix (first run: strict-mode violation because the default-selected available module renders both its card heading and the `Activation impact · …` heading; locator narrowed to `exact: true`, no product change). Operator upserts a unique `available` module depending on `learning`; REST row verbatim and summary counts equal a recount of the returned list; non-operator owner 403; operator UI `/platform/modules` shows the card, `Review impact` opens dependency closure/impact, activation button disabled with the managed-through-Go-API reason; ID locale 390px; zero page errors. |
| Regressions (Chromium) | Combined 9 files (`platform-plans` 2 + `platform-modules` 2 + `platform-usage` 2 + `platform-tenants` 2 + `platform-overview` 2 + `platform-settings` 2 + `platform-support` 2 + `branding` 2 + `account` 1 = 17 tests): 16 passed, 1 failed (`platform-support` UI sign-in timeout, `#signin-email` persisted — sign-in rate-limit behavior). Isolated rerun of `platform-support.spec.ts` after clearing `identity_rate_limits` on the disposable DB: **2/2 PASS**. All 17 covered; limiter not weakened. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `qshgrH6NwjUymbcGj6ezJ` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- PL-03 publish dialog copy is stale in two places and is recorded, not
  claimed accurate: the confirm label/alerts still speak of
  re-authentication and "Not executed in this demo", while the live
  action calls the real publish endpoint directly and does not send the
  typed reason to Go. The endpoint behavior above is what was proven; a
  copy-only follow-up should make the dialog truthful.
- PL-03: plan creation/edit is REST-proven only (the screen has no
  create/edit form); no subscription assignment and no public-plans
  assertion in this spec; publishing never migrates existing tenants.
- PL-04: module upsert is REST-proven only (no catalog create/edit UI);
  per-tenant activation/deactivation goes through tenant routes and was
  not exercised here; tenant usage is derived only from returned refs.
- Non-operator browser denial is Go-enforced (`PlatformPolicy`) and
  REST-proven (403 on reads and on plan create); the non-operator browser
  path remains `NOT_RUN` for both screens.
- No Go/OpenAPI/migration change in this slice.

# WP14-M — TN-06 tenant modules + PL-03 publish-copy correction

Date: 2026-12-10. Live Chromium proof of TN-06 tenant module activation
plus the truthful PL-03 publish-dialog copy correction, against Go and
disposable PostgreSQL (`dexotic_be00_live`, canonical migrations 1–31) on
the live stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=tdt0IeA8k22CMEF6M8E7p`). No G0–G5 gate is
approved by this record. No Go/OpenAPI/migration change in this slice.

## TN-06 tenant modules (`runtime.live.ts` TN-06, `ModulesScreen.tsx`)

- Go (entitlements): `GET /tenants/{slug}/modules`,
  `POST /tenants/{slug}/modules/{moduleKey}/activate|deactivate`, behind
  verified membership (`tenantAccess`). `Catalog` resolves core + plan +
  add-on sources with dependency closure (`domain/entitlement.go Resolve`);
  a fresh tenant (no plan) shows `learning` enabled/core and available
  add-ons `available`.
- Activation (`ValidateActivation`, `CanManageEntitlements` owner/admin):
  core modules and locked/not-offered modules are refused, already-enabled
  is conflict, missing prerequisites are validation errors; success writes
  the tenant-module row plus append-only tenant change and outbox event in
  one transaction and returns `{moduleKey, state:"enabled"}`.
- Frontend loader maps rows verbatim (`mapModules`); the activation action
  port posts the fixed catalog reason and maps `400|409|403 → blocked`,
  `401 → requires_reauth`, success → `saved` with the Go state. Enable is
  the only live path: the screen's Disable button stays honestly disabled
  with its impact-review reason (no deactivate call from this screen).

## PL-03 publish copy correction

- `PlatformPlansScreen.tsx`: confirm label is now “Confirm publish”, the
  hint no longer claims audit storage, the dialog no longer claims
  re-authentication/second approval, and the demo-only danger alert became
  an info “New subscriptions only” note. EN strings changed; matching ID
  catalog entries added in `id/platform.ts`.
- Demo adapter (`mocks/adapter.ts` `plan_publish`): the `requires_reauth`
  message now says publishing is recorded for server execution in the live
  runtime and that nothing changed in the demo (status value unchanged, so
  existing unit expectations still hold; line re-wrapped for the guard).
- The live publish action still calls the real Go endpoint directly and
  does not send the typed reason (Go publish accepts no reason); the
  dialog copy no longer claims otherwise.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0 (after fixing one spec spread typing error found by the live build). |
| Line guard | `npm run guard:lines` → `OK (678 files, 3111 legacy lines over 120)` EXIT 0 (baseline pruned twice for resolved PL-03/demo lines; new spec within limit). |
| Chromium (`tenant-modules.spec.ts`, new) | **3/3 PASS** after a spec-only locator fix (first run: `.last()` matched the card header without a button; filter now requires heading + button, no product change). Operator upserts a unique `available` probe module depending on `learning`; fresh owner workspace `canManage:true`, `learning` enabled/core, probe `available`, summary equals recount of returned rows; non-member second owner 404 on read and activate; owner UI `/t/{slug}/modules` reviews activation impact, confirms “Request activation” (POST 200), sees `{key} is now enabled for this workspace.`, REST poll shows `enabled`/`addon`/`activated:true`, reload renders Enabled with Disable disabled; duplicate activation and core `learning` activation refused 409; zero page errors. |
| Chromium learner path (same spec) | Invited learner accepts by token (by-ID 403 first), reads catalog `canManage:false`/`role:learner`; REST activation 403; browser activation dialog shows “tenant administrator role required”; probe stays `available`/`activated:false`; ID locale 390px `scrollWidth ≤ 390`. |
| Chromium (`platform-plans.spec.ts`) | **2/2 PASS** on the new build `tdt0IeA8k22CMEF6M8E7p` (draft → UI publish → `published`, republish 409, ID 390px) — the corrected copy renders in the live bundle. |
| Regressions (Chromium) | Combined 10 files (`tenant-modules` 3 + `platform-plans` 2 + `platform-modules` 2 + `platform-billing` 2 + `platform-usage` 2 + `platform-tenants` 2 + `platform-overview` 2 + `platform-settings` 2 + `branding` 2 + `account` 1 = 20 tests): 18 passed, 2 failed (`platform-settings` UI sign-ins timed out, `#signin-email` persisted — sign-in rate-limit behavior). Isolated rerun of `platform-settings.spec.ts` after clearing `identity_rate_limits` on the disposable DB: **2/2 PASS**. All 20 covered; limiter not weakened. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `tdt0IeA8k22CMEF6M8E7p` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Tenant-module deactivation from this screen stays `NOT_RUN` (Disable is
  disabled by design; the Go deactivate route was not exercised here).
- Locked-module activation, missing-prerequisite activation, and
  plan-included module states were not seeded in this spec (fresh tenants
  have no plan); activation of an unknown module key was not exercised.
- Non-member browser denial is REST-proven (404) only; the learner browser
  path is proven above.
- PL-03: the typed publish reason is still not sent to Go (no field in the
  endpoint); plan create/edit UI and subscription assignment remain
  REST-only; demo publish still returns `requires_reauth` status by design.
- No Go/OpenAPI/migration change in this slice.

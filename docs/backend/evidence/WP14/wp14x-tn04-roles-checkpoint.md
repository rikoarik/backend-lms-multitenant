# WP14-X — TN-04 tenant roles & permissions

Date: 2026-12-10. Live Chromium proof of the tenant roles screen
(TN-04), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`). No G0–G5 gate is
approved by this record. Frontend-only proof (new spec); no
Go/OpenAPI/migration or product change.

## TN-04 (`live/modules/tenant.ts`, `features/tenant/RolesScreen.tsx`)

- Loader composes exactly two real reads: `GET /tenants/{slug}/members`
  and `GET /tenants/{slug}/branches`. Role cards are derived from the
  returned member records only (count per role); role description,
  scope label and grant summary render the honest `—` /
  "not exposed by the API" text because no endpoint returns them.
- No endpoint returns a permission matrix or branch grants: the
  matrix renders its "Permission matrix not provided" state with
  `areas: []` ("0 permission areas"), branch-grant rows show `—` per
  branch, and no grant level (Full/Scoped/No grant) is ever displayed
  as a fact. The page carries the "Client-side preview is not
  security" disclaimer naming `GET /members` as the only source.
- Role/ownership changes have no endpoint (probed 404 in REST for
  both transfer-owner and members/role): the card-level "Unavailable"
  action is disabled with `disabledReason` "Role and ownership
  changes have no API endpoint…", the high-risk dialog's confirm goes
  through `requestTenantChange` which is `unavailable()` in
  `runtime.live.ts`, so confirming records nothing and shows the
  blocked "The ownership review could not be started." alert with the
  owner count unchanged in REST; the per-role "Preview grant change"
  executes nothing by design ("No role, branch scope or grant is
  changed…").
- Visibility is membership-scoped, not grant-gated for reads: the
  owner view counts the pending `invited` learner (learner=2), while
  learner/instructor views count active members only (learner=1);
  a non-member reads 404 on both members and branches. Grant actions
  (Review high-risk change, Preview grant change) are disabled for a
  learner via `scope.grants.roles` (owner/admin only).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (689 files, 3111 legacy lines over 120)` EXIT 0. |
| REST probe (`probe-tn04.py`) | Fresh tenant `live-tn04-1a542194`: owner members `{'owner':1,'instructor':1,'learner':2}` (incl. pending invited), instructor/learner members learner=1 (active only), branches `[ANX4, MAIN]` for all members; non-member 404 on members and branches; `POST /transfer-owner` and `POST /members/role` probed 404. |
| Chromium (`tenant-roles.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=TnTD-q3zcVaLqD6yHY44a` (isolated rerun). First runs 2/3 on strict-mode duplicate-text locators (disclaimer text appears in both the top alert and the empty-matrix alert; high-risk requirement appears in the card and the dialog) — spec-only `.first()` corrections, no assertion weakened. Owner: "3 roles", "0 permission areas", matrix-not-provided state, MAIN+ANX4 branch rows, Unavailable disabled; grant preview opens and executes nothing; high-risk confirm blocked with owner count unchanged in REST. Learner: preview with grant actions disabled. ID locale 390px `scrollWidth ≤ 390`. Zero page errors. |
| Regressions (Chromium) | Combined roles+members+branches run: 6 passed, TN-04 3 hit sign-in 429 (30/min disposable limiter); TN-04 isolated rerun **3/3** after clearing disposable `identity_rate_limits` (limiter not weakened). Neighbourhood members/branches already green in this run. |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains live-built `TnTD-q3zcVaLqD6yHY44a` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Real permission-matrix/branch-grant reads, role assignment and
  ownership transfer: no endpoints exist; disabled/preview states are
  shown, not exercised as saves.
- admin/branch_admin read ceilings and revoked/suspended member
  counting remain outside this proof (unit-covered).
- No Go/OpenAPI/migration change in this slice.

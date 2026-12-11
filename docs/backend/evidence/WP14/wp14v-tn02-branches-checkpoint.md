# WP14-V — TN-02 tenant branches

Date: 2026-12-10. Live Chromium proof of the tenant branches screen
(TN-02), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, `BUILD_ID=fXFISk7eU9KF_6q62mUBk` — same bundle as
WP14-U; this slice needed no product-code change). No G0–G5 gate is
approved by this record. Frontend-only proof: **no** Go/OpenAPI/
migration/product-code change.

## TN-02 (`live/modules/tenant.ts`, `features/tenant/BranchesScreen.tsx`)

- Loader composes exactly one real read: `GET /tenants/{slug}/branches`
  (membership-scoped; non-member second owner 404 "tenant not found"
  on read and create — REST-proven). Metrics count only returned
  records: active count filters by server status; the plan branch
  limit is `maxBranches: 0` with the note "The plan branch limit is
  not returned by the API" — never guessed.
- Departments/groups render honestly empty: `departments: []` plus
  "Departments and groups are not exposed …" warning and the
  "No departments are configured in this branch scope." empty text.
  Capacity/limits copy states capacity and structure counts are not
  part of the branch projection and shows `—`.
- Create is the only wired mutation: `saveBranch` POSTs
  `{code, name, timeZone, address: ""}` to
  `POST /tenants/{slug}/branches`. The dialog drops capacity/status
  in live mode ("Capacity and status are not part of branch creation
  and are not sent"), uppercases the code client-side, and the
  server re-validates: missing/invalid code → 400 "branch code must
  be 2-6 uppercase alphanumeric characters", unknown field (e.g.
  `capacity`) → 400 "invalid JSON body", duplicate code → 409
  "record already exists". Edit has no endpoint: the edit button is
  disabled live with "Editing a branch has no API endpoint in this
  build; only creation is supported.", and `saveBranch` with an id
  returns blocked rather than silently duplicating. "Change mapping"
  is disabled with its no-endpoint reason.
- Navigation uses the established workspace-open flow (workspaces
  screen "Open workspace" → tenant switch, then `goto` branches);
  a direct deep-link `goto` to a non-active slug can stall on
  "Switching workspace context" (same trap as WP14-U).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (687 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| REST probe (`probe-tn02.py`) | Fresh tenant `live-tn02-16af4b4e`: provision 201 (MAIN active); no-code 400 "branch code must be 2-6 uppercase alphanumeric characters"; lowercase `anx9` 201 stored as `ANX9` (server uppercases); duplicate `MAIN` 409 "record already exists"; unknown `capacity` field 400 "invalid JSON body"; owner/learner list 200, learner create 403 "tenant administrator role required", non-member list/create 404. |
| Chromium (`tenant-branches.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=fXFISk7eU9KF_6q62mUBk`. Owner: MAIN row + "1 active branches", honest empty-department/limit copy; invalid code `A` → server 400 text visible, dialog stays open; `anx9` → "Annex (ANX9) was created.", row durable (REST poll contains `ANX9`), count 2; duplicate `MAIN` → 409 "record already exists" blocked, still 2 rows. Learner: list readable, Add branch disabled, REST create 403. ID locale at 390px `scrollWidth ≤ 390`. Zero page errors. |
| Regressions (Chromium) | Isolated reruns after clearing disposable `identity_rate_limits`: tenant-branches+tenant-overview **5/5 PASS**, teach-overview+media-library **6/6 PASS** (limiter not weakened). |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `fXFISk7eU9KF_6q62mUBk` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Inactive-branch rendering (selectable=false, read-only warning)
  is unit-covered by the loader mapping; no inactive branch exists
  in the live fixture (creation always yields `active`).
- Branch edit/deactivate endpoints do not exist; the disabled-edit
  state is shown, not exercised as a save.
- admin/branch_admin create grants not exercised (owner proven,
  learner denied); plan-limit enforcement at the server ceiling
  not probed (no seed at limit).
- No Go/OpenAPI/migration change in this slice.

# CP-01/CP-02 — branch-scoped groups, roster controls, active headcount

Date: 2026-12-11. Scope: the approved follow-up to the C1–C3/C6–C7 corporate
slice plus the L1 branch grant. C4 (supervisor evidence scope), C5 (onboarding
automation) and C8 (broader branch-scoped corporate reads) remain undecided and
are **not** implemented here. No gate approval or deployment is claimed.

## What changed

### Backend (`internal/corporate`)

- `WorkspaceAccess.CanAccessBranch` reads the verified L1 branch grants: a nil
  or zero branch is tenant-scoped, owners/admins stay tenant-wide, everyone else
  needs an explicit grant.
- Group visibility and management now resolve per group: owners/admins anywhere,
  `branch_admin` only inside a granted branch, `supervisor` only for a group
  where that user is the active `supervisor` member. Enforced on
  `Overview` (group list), `GroupMembers`, `AddGroupMember`, `RemoveGroupMember`
  and `AssignPathToGroup`. `GroupRepo.Supervises` is the new port method.
- `CreateGroup` rejects a branch outside the caller's grants (403) and the insert
  validates `branch_id` against `branches(tenant_id, id)`, so a tenant-wide role
  submitting a foreign branch gets 404 without leaking existence.
- Derived `headcount` and `manager` now join `memberships` with
  `status = 'active'`, so a revoked membership leaves both the count and the
  supervisor name (C6, C7 role display).

### Web (CP-01)

- New "Group members" card: roster for the selected group, add (member or
  supervisor) and remove controls, driven by the existing group-member
  endpoints. After creating a group the roster follows the new group; with more
  than one group a selector switches between them.
- CP-01 payload gains `groupRosters`, `groupMemberOptions` (active tenant
  members only) and `canManageGroupMembers`; a failed roster or directory fetch
  degrades to an empty list instead of fabricating rows.
- ID catalog: new roster labels translated.

### Contract

`shared/contracts/openapi/v1.yaml` already described the group-member
operations (provisional); no schema change was needed for this slice.

## Verification

| Layer | Command | Result |
|---|---|---|
| Go build/vet/test | `go build ./backend/... && go vet ./backend/... && go test ./backend/... -count=1` | PASS (all packages) |
| Corporate handler | `go test ./backend/internal/corporate/...` | PASS — `TestBranchAdminSeesOnlyGrantedGroups` (granted group visible, ungranted create 403, ungranted member read 403) and `TestEmployeeGroupMembershipAndGroupAssignment` (supervisor reads own group, unsupervised supervisor 403, supervisor membership write 403) |
| Web suite | `npm test --workspace @lms/web` | 637/637 PASS (42 files) — includes 25 corporate adapter tests and the i18n catalog coverage test |
| Static | `npm run typecheck -w @lms/web`, `npm run lint -w @lms/web`, `npm run guard:lines`, `git diff --check` | PASS; line guard OK (715 files, 3082 legacy) |
| Production build | `NEXT_DIST_DIR=.next-live-cp2 NEXT_PUBLIC_LMS_API_URL=… npm run build --workspace @lms/web` | PASS |
| Live browser | `playwright test -c playwright.live.config.ts corporate-groups.spec.ts` | **1/1 PASS**, then `--repeat-each=2` **2/2 PASS** on a fresh corporate tenant |

### Live browser flow (real Go + PostgreSQL 18.6, `dexotic_be00_l1`, 32 migrations)

1. CP-01: create group → reload → row present with headcount 0.
2. Roster: add the learner (member) through the UI, then add the second account
   as `supervisor`; both success alerts appear and the derived headcount reads 2.
3. API read-back of the roster returns exactly the two users with
   `supervisor` on the second.
4. CP-02: a **freshly created active path** is assigned to the group through the
   UI → "Assigned to 2 members"; both assignment rows persist for both learners
   after reload, both `Pending`.
5. Remove the supervisor → headcount drops to 1, roster API returns the learner
   only, and the already fanned-out assignment stays.
6. CP-01 at 390 px: `scrollWidth - innerWidth <= 1`.

The second repeat covered the multi-group selector path; the assignment
fan-out is idempotent, so the run creates its own path instead of reusing one.

### Branch-scope checks against the real API (`cp2-scope.sh`)

Owner creates two branches and two branched groups, invites a `branch_admin`,
grants only branch A, then:

| Check | Status |
|---|---|
| branch_admin `GET /corporate/overview` | 200 — only branch A groups returned, branch B group absent |
| `GET …/groups/{branchB}/members` | 403 |
| `GET …/groups/{branchA}/members` | 200 |
| `POST /corporate/groups` with branch B | 403 |
| `POST /corporate/groups` with branch A | 201 |
| `POST /corporate/groups` with an unknown branch | 403 (no existence leak) |
| `POST …/groups/{branchA}/members` (member, supervisor) | 201, 201 |
| `POST …/groups/{branchB}/members` | 403 |
| `POST …/groups/{branchB}/assignments` | 403 |

### Active-only headcount

A third active member joined a branch A group (headcount 3, manager
"CP2 supervisor"). Its membership was set to `revoked` in the disposable
database, and the same read returned headcount 2 with the manager unchanged —
`headcount` is derived from active memberships, not a stored counter.

### PostgreSQL read-back

- Latest UI group: 1 roster row, `member:active`, after the supervisor removal.
- `corporate_assignments` for each group: 2 rows (learner + supervisor) and a
  duplicate check on `(tenant, path, learner)` returned 0 duplicate rows, proving
  the repeat fan-out did not double-insert.

## Disposable environment used

`127.0.0.1:18097` (Go API, `LMS_PLATFORM_ADMIN_EMAILS=cp2-admin@example.test`
for plan provisioning), `127.0.0.1:3033` (`NEXT_DIST_DIR=.next-live-cp2`,
live runtime, `NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18097/api/v1`), tenant
`cp2-corp-179698199729380` provisioned by the pre-verified owner
`l1-primary@example.test`. Registration alone is not enough to provision:
`Provision` requires `actor.EmailVerified`.

## Limitations / not covered

- C4/C5/C8 remain undecided; supervisor assignment/evidence scope, onboarding
  automation and branch-filtered assignments/programs are unchanged.
- The browser run covers the owner role only. `branch_admin` and `supervisor`
  scope was verified through real HTTP calls, not a rendered screen.
- Live locale coverage is English; the 390 px check is English only. The new
  labels are present in the Indonesian catalog and covered by the i18n test.
- CP-01 fetches each visible group's roster, one request per group (N+1) — fine
  for current group counts, but it needs a batched read before large tenants.
- `GET /tenants/{slug}/members` returns the member directory to any tenant
  member (pre-existing behaviour), which the roster picker relies on.

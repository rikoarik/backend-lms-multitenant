# CP-01/CP-02 employee groups — live checkpoint

Date: 2026-12-11. Status: backend + live UI integrated and verified; C4/C8
branch scoping and C5 onboarding semantics remain deliberately out of this
slice. No gate approval claimed.

Decisions applied: owner accepted C1–C3, C6 and C7 (defaults) on 2026-12-11
(`docs/backend/decisions/open-decisions-2026-12-11.md`).

## What changed

### Backend (`internal/corporate`)

- Domain: `Group` (optional branch, state, supervisor, derived headcount),
  `GroupMember`, group normalization and `CanManageGroups`
  (owner/admin/branch_admin). No stored headcount counter.
- Application: `CreateGroup`, `AddGroupMember` (active workspace membership
  only), `RemoveGroupMember`, `GroupMembers`, `AssignPathToGroup`.
  Group assignment fans out one row per active member, idempotent on
  `(tenant_id, path_id, learner_user_id)`; `group_id` is retained for
  reporting. Overview now returns groups for non-learners; learners keep their
  own-assignment view.
- PostgreSQL: `GroupRepo` over the existing `corporate_groups` /
  `corporate_group_members` tables (no migration needed); supervisor and
  headcount derived in SQL. `AssignmentRepo.CreateForGroup` uses
  `ON CONFLICT DO NOTHING` and returns the inserted count.
- HTTP: `GET/POST /corporate/groups`,
  `GET/POST /corporate/groups/{groupId}/members`,
  `DELETE …/members/{userId}`,
  `POST …/groups/{groupId}/assignments`. Tenant scope and role checks stay in
  Go; the screen is never the authority.

### Contract

`shared/contracts/openapi/v1.yaml` and `docs/backend/contracts/wp11.openapi.yaml`:
added the five group operations, `CorporateGroup`, list/member/assignment
schemas and envelopes, and `groups` on the overview. All remain
`x-provisional: true`.

### Web

- `corporate.client.ts`: group DTOs and calls.
- `corporate.ts` adapter: CP-01 maps real groups, supervisor and derived
  headcount/completion into `groupsTable`; `canManage` is role-derived.
  CP-02 exposes active paths and groups (`assign`) and implements
  `createCorporateGroup` / `assignCorporatePathToGroup`.
- CP-01 renders an Employee groups card and a Create group form (owner/admin/
  branch_admin); CP-02 renders an Assign a path to a group form.
- ID catalog: new labels translated.

## Verification (exact commands)

| Layer | Command | Result |
|---|---|---|
| Go unit/handler | `go test ./backend/internal/corporate/...` | PASS — domain, transport; new `TestEmployeeGroupMembershipAndGroupAssignment` covers create, membership, overview headcount/manager, group fan-out, repeat fan-out (0 created / 2 skipped) and supervisor 403 |
| Go build/vet | `go build ./...`, `go vet ./...` | EXIT 0 |
| PostgreSQL integration | `LMS_TEST_DATABASE_URL=… go test -count=1 -tags=integration ./internal/corporate/...` | PASS — overview key set now includes `groups`; RLS isolation unchanged |
| Adapter | `npx vitest run lib/api/live/modules/corporate.test.ts` | 23/23 PASS — groups table/headcount/completion, group action paths and bodies, all-assigned blocked state |
| Web suite | `npx vitest run` | 635/635 PASS |
| Static | `npm run verify:static` (baseline, line/token/architecture/route/backend guards, typecheck, lint) | EXIT 0 |
| Production build | `NEXT_PUBLIC_LMS_API_URL=… npm run build` | EXIT 0 — no demo modules in output |
| Live browser | `PW_… npx playwright test e2e-live/corporate-groups.spec.ts --config playwright.live.config.ts` | **1/1 PASS** on a disposable PostgreSQL 16 stack: created a group in CP-01, added an active member, assigned the active path in CP-02, reloaded and read the persisted pending assignment; CP-01 at 390 px had no horizontal overflow |
| Database read-back | `psql` on `dexotic_corp_e2e` | group has 1 active member; 1 `corporate_assignments` row for the tenant |

The live stack used `dexotic_corp_e2e` (canonical 31 applied with `psql -f`),
Go API on `127.0.0.1:18096`, live Next build on `127.0.0.1:3032`, and a
disposable corporate tenant with the learning entitlement enabled. Servers were
stopped and `runtime.ts` restored to demo after the run.

## Deliberately not in this slice

- **C4 supervisor scoping** and **C8 branch-scoped reads** need the L1
  membership↔branch grant; until then the server is tenant-wide for corporate
  reads and the screen says so.
- **C5 onboarding/SOP path kind and auto-assign on group join** were not part of
  the accepted C1–C3/C6–C7 set.
- Member picker, group archive UI and supervisor assignment UI are API-only
  (the screen creates groups and assigns paths; membership is managed through
  the endpoint). Recorded as follow-ups, not claimed as UI-verified.
- Browser E2E covers one locale/width pair; full EN/ID and six-width matrix is
  the regression suite's job, not this checkpoint.

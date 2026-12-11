# L1 branch grants checkpoint (owner decision 2026-12-11)

Scope: decision L1 only (authoritative membership-to-branch grants). Live consent withdrawal (L4), consent revisions (L5), standalone roster (L2/L6), and recording replay remain their own slices. Production deployment, remote push, and G0-G5 approval are not part of this slice.

## What changed

- Migration `000032_membership_branches.sql`: tenant-qualified unique keys on `memberships(tenant_id,id)` and `branches(tenant_id,id)`; `membership_branches` grant table (FK to membership and branch, `ON DELETE CASCADE`) and append-only `membership_branch_events`; both tables forced RLS with manager-only insert/delete policies and an insert-only audit policy binding `actor_user_id` to the transaction identity. Canonical manifest entry added.
- Tenancy service: `WorkspaceAccess` carries explicit branch grants; owner/admin remain tenant-wide. `GET`/`PUT /tenants/{slug}/branch-grants` are manager-only (owner/admin). PUT requires an explicit `granted` flag; grant/revoke are idempotent and retries do not append duplicate audit events. Scoped branch listing and workspace switch use the same grant resolution.
- Live service: `IssueJoin`, attendance, replay, consent, host lifecycle, recording publish, and review paths check current branch access before relying on saved consent or acting. Branched offerings need the session branch grant and the offering/course branch scopes. Scheduling validates that both branch and offering belong to the tenant in the database, not only in service memory.
- Web: TN-04 exposes grant/revoke controls and feedback after reload; the saved workspace branch falls back after revocation. Demo mode keeps `setBranchGrant` unavailable and does not fabricate live results.
- OpenAPI: provisional branch grant endpoints and learner-selection context are described in `shared/contracts/openapi/v1.yaml` (version unchanged, as a provisional contract).

## Verification (final tree)

- `gofmt` on touched Go files; `go build ./backend/...`, `go vet ./backend/...`, `go test ./backend/... -count=1`: all packages pass. Live handler coverage adds `TestLiveBranchGrantIsRequiredAfterConsent`.
- `npm test --workspace @lms/web`: 635/635 passed. `npm run typecheck -w @lms/web` and `npm run lint -w @lms/web`: pass. Line guard OK (715 files, 3082 legacy lines over 120) after pruning 5 resolved entries. `git diff --check`: clean.
- Migration 32: PostgreSQL 18.6 clean install, upgrade from step 19, and independent logical restore using `bash backend/db/verify/be00.sh`. Optional broader `--go-integration` was `NOT_RUN`; this does not close BE00 reconciliation.
- Real-service Chromium against Go and the disposable PostgreSQL cluster (all 32 migrations), build `nDkvktf6fpsNvNCG4MsmG`: `tenant-roles.spec.ts` 4/4 (`owner grants and revokes a branch; member can select only the granted branch`, including denial for ungranted/non-manager operations, idempotent retry, Escape cancellation, Indonesian at 390px without overflow), `live-sessions.spec.ts` 5/5 including the new branched-offering grant-after-consent case (schedule with foreign branch/offering `404`, consent `403` without grant, `200` after grant, `403` on detail and join-token after revoke). One earlier run failed the ID 390px case with sign-in `429` before provisioning; the isolated rerun passed `1/1` after only restarting the disposable API (fresh in-memory limiter), without weakening the limiter.
- PostgreSQL read-back for `live-tn04-86b60c83` / `ANX4` showed `{t,f}`, both events attributed to the owner, and no remaining grant after revoke. Grant/revoke retries did not append duplicate events.
- Live production build on the final tree: `NEXT_DIST_DIR=.next-live-l1-final npm run build --workspace @lms/web` passes (Next.js 16.5.0, TypeScript, 26 static pages). The disposable stack (`127.0.0.1:18097`, `127.0.0.1:3033`, database `dexotic_be00_l1`) was serving the updated Go code when the branched test passed.

## Not covered / blockers

- L2-L6 participation and R1-R3 review corrections are separate slices; R1 review scope is wired in `branch_access.go` but appointment/attendance correction workflows are not implemented here.
- Corporate C2/C6 enforcement (scoped corporate reads, active-membership headcount, CP-01 roster UI) remains pending; this slice only exposes the grant fields to corporate ports.
- RTC/provider evidence remains `NOT_RUN`: join tokens still fail closed with `503` when no RTC is configured, and replay/recording stay `NOT_RUN` in production configuration.

## Next dependency-ready task

Corporate groups follow-up: enforce L1/C2 branch scope in corporate group use cases, active-membership headcount, `branchId` tenant validation, and CP-01 member add/remove UI; verify CP-01 -> CP-02 create/add/remove/assign/retry. C4/C5/C8 remain undecided and are not to be invented.

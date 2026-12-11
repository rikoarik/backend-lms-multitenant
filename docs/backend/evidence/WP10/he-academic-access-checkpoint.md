# WP10 / J09: HE-01 academic setup authorization

## Implementation

- Go `GET /tenants/{tenantSlug}/higher-education/academic/setup` resolves the authenticated actor's active tenant membership and requires `owner` or `admin` before reading programs and semesters. Higher-education preset and Learning entitlement still apply. The program-specific curriculum GET uses the same role check and retains its tenant-qualified program lookup.
- Both OpenAPI contracts document the provisional setup path and curriculum read policy. No migrations, write grants, or branch/program grants changed. Shared `/academic` still returns the existing program and semester data to owner, admin, branch admin and instructor; this is not a restriction on data exposed by that shared endpoint.
- The HE-01 typed web adapter uses `/academic/setup` and stops on denial. An authorized empty workspace still skips the curriculum request. HE-03 retains `/academic`; HE-02 is maintained separately. No navigation or E2E edits in this slice.

## Verification

- PASS: `go build ./backend/...`, `go vet ./backend/internal/highered/...` and `go test -count=1 ./backend/...` (no failures). Focused run: `go test -race -count=1 ./backend/internal/highered/... ./backend/apps/api`. The router tests use in-memory repositories and a fake membership accessor/entitlement gate. They assert owner/admin access to empty setup, instructor/branch-admin/learner denial with no data, preset and entitlement denial, a populated owner read, and the shared-read and curriculum role matrices.
- PASS: from `frontend/`, `../node_modules/.bin/vitest run lib/api/live/modules/sectors.test.ts` (34 tests). Stubbed HTTP verifies that instructor denial does not fall back to the shared empty academic response or request curriculum.
- PASS: focused ESLint for `sectors.ts`, `sectors.client.ts` and `sectors.test.ts`; `gofmt -l` on the touched Go files; `git diff --check`; `npm run guard:lines` (645 files, no new violations); `node tools/guard-backend.mjs`; `npm run guard:architecture`; `npm run guard:routes`; `npm run guard:integration`. Both OpenAPI YAML files parsed and the affected operations' local references resolved.
- PASS: `../node_modules/.bin/tsc --noEmit --incremental false` from `frontend/` with no diagnostics.
- NOT_RUN: updated live browser and real Go/PostgreSQL verification. No running server was restarted; live verification requires an API built from this change and pointed at a verified QA database. Prior live browser evidence covers the old endpoint only.
- Concurrent change: the HE-02 adapter moved to `/academic/setup` while this slice was open. That is HE-02's call and is not reverted here; it extends the owner/admin boundary to HE-02 and needs its own verification.

Next: run the owner/admin and instructor deep-link checks with the updated Go API and live web app against the QA database. This is partial evidence for `E2E-J09-P/N` and `TC-FR-19-P/N`, not gate or release approval.

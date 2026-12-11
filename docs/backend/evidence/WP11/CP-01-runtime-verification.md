# WP11 CP-01 runtime verification — corporate overview read slice

Date: 2026-12-09
Team: WP11 backend
Status: **PASSED** against a guarded local scratch PostgreSQL at migration
state ~000019. Latest-migration path is **NOT_RUN** because the current
migration manifest cannot load (see Blockers). Contract stays
`x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

Verified only the existing corporate overview read slice:

- `GET /tenants/{tenantSlug}/corporate/overview`
- application policy in `backend/internal/corporate/application`
- handler DTO in `backend/internal/corporate/transport/http`
- repository SQL and `corporate_course_completion` projection
- runtime RLS and tenant/role isolation

No frontend screen, E2E, application server, business rule, write endpoint or
migration was changed. The only non-test change is one provisional-contract
enum correction recorded below.

## Environment

| Item | Value |
|---|---|
| Database | `dexotic_lms_test` on local Unix socket (`/tmp`) |
| Runtime role | `dexotic_app` — `NOLOGIN`, `NOSUPERUSER`, `NOBYPASSRLS` |
| RLS | `row_security_active` true inside the scoped transaction |
| Target guard | name must match `^dexotic_(lms_test|free_course_[a-z0-9]+)$`, host must be a local socket or loopback; any fallback host must be local |
| Env contract | `LMS_TEST_DATABASE_URL` must be set explicitly; the suite skips rather than defaulting when it is unset |
| Scratch schema | corporate tables and `corporate_course_completion` present; `course_offerings.course_version_id` absent |

The scratch database predates `000020_offering_version_pin.sql`. The seed
helper checks `information_schema` and writes the offering shape the applied
schema actually has, so the same test runs on an old scratch clone and on a
fully migrated one without claiming coverage it does not have.

## Commands and results

| Command | Result |
|---|---|
| `cd backend && gofmt -l internal/corporate` | empty output, exit 0 |
| `cd backend && go vet -tags=integration ./internal/corporate/...` | exit 0 |
| `cd backend && LMS_TEST_DATABASE_URL='postgres:///dexotic_lms_test?host=/tmp&sslmode=disable' go test -count=1 -tags=integration -v ./internal/corporate/infrastructure/postgres_test/` | PASS — `TestCorporateTestTargetGuard` (5 subtests), `TestCorporateOverviewRuntime`, `TestCorporateRLSTenantIsolation` |
| `cd backend && LMS_TEST_DATABASE_URL='postgres:///dexotic_lms_test?host=/tmp&sslmode=disable' go test -count=1 -race -tags=integration ./internal/corporate/...` | PASS — domain, http, postgres_test all `ok`; application and postgres adapters have no test files |
| `node tools/guard-backend.mjs` | `backend guard: OK` — import boundaries, handler has no direct SQL, domain has no chi/pgx, `x-provisional` present |
| `npm run guard:lines` | **FAIL, not from this slice** — three long lines in `frontend/lib/api/live/modules/corporate.ts` (149, 190, 193), an untracked file being edited concurrently. No `backend/internal/corporate` or contract violation is reported. |
| `cd backend && MIGRATION_DATABASE_URL=... go run ./apps/migrate --run-id cp01-verify` | FAIL before connecting — `duplicate migration version 20: 000020_account_selfservice.sql and 000020_offering_version_pin.sql` |

## What the runtime test proves

`TestCorporateOverviewRuntime` uses the real guard, `db.Pool`, the real
repository factory, the real handler and the chi router against PostgreSQL; it
does not stub the database.

- Request role and RLS: the scoped transaction runs as `dexotic_app` with RLS
  active; tenant A sees its 2 programs and 0 rows named `Hidden`.
- Cross-tenant write: inserting a program for tenant B under tenant A scope is
  rejected by the `WITH CHECK` policy, through both `db.Pool.Do` and a direct
  `SET LOCAL ROLE` transaction.
- Tenant isolation: tenant B's overview returns only its own program, path and
  assignment, never tenant A rows.
- Learner filtering: the admin sees 3 assignments (including the revoked one),
  learner A sees only their own 1, learner B sees only their own 2.
- Learner name: resolved from real `users` + `memberships` rows, not a fixture.
- Derived completion: 100% from required-lesson progress through the
  `corporate_course_completion` view; a path with an unmeasurable item still
  measures only the linked course.
- Compliance: `pending` for a future due date, `overdue` for a past due date,
  `revoked` for a revoked assignment. Nothing is posted or cached.
- Retraining validity: `validityExpiresAt` equals `completed_at + validity_days`
  to the second (`2026-09-07T12:00:00Z`), and is null for an incomplete
  assignment.
- Authorization: `403` for a finance role, for a non-corporate preset, for a
  disabled learning entitlement, and for an unauthenticated request.
- DTO parity: the `data` object has exactly `assignments`, `competencies`,
  `paths`, `programs`, plus a non-empty `correlationId`; the test pins the key
  set so the payload cannot grow an undocumented block.

`TestCorporateRLSTenantIsolation` now uses the same guarded database opener, so
the RLS table/view counts, cross-tenant `WITH CHECK` rejection, empty-scope read
and 8-way concurrent scope isolation all run behind the same target guard.

## Contract change

`AssignmentView.compliance` in `docs/backend/contracts/wp11.openapi.yaml`
listed `pending, overdue, completed, waived` but the handler returns
`revoked` from `domain.Compliance` for a revoked assignment, and the runtime
test observed it. The enum now includes `revoked`. This is a provisional
contract correction to match implemented, tested behavior; it does not change
any business rule.

## CP-01 groups and onboarding

There is no corporate group read model in the API or the provisional contract.
The overview payload deliberately has no `groups` or `onboarding` key. The live
CP-01 adapter returns `groups: []` and `onboarding: []` with a `scopeNotice` and
notes that state the omission; onboarding is represented by programs, paths and
path items, which the payload already carries.

`corporate_groups` and `corporate_group_members` exist in the schema for
assignment grouping and membership, not for a listing endpoint. So the empty
list is an intentional, documented omission for this slice, not a contract
parity gap. A corporate group/onboarding management API remains unimplemented
scope.

## Not run / blockers

- Latest-migration path: the migration manifest is currently invalid (duplicate
  versions 20 and 21), so `apps/migrate` cannot build a fully migrated
  disposable database. The scratch database stays at ~000019 and the
  offering-version-pin branch is not exercised. This is outside this slice and
  needs the migration owners to renumber the collided files.
- No application server and no HTTP E2E: the handler is exercised in-process
  through its real router and pools, not through a listening API.
- Frontend loader and CP-01 rendering are not exercised here (out of ownership);
  `frontend/lib/api/live/modules/corporate.ts` was being edited concurrently.
- Contract-wide error shape: `httpapi.WriteError` emits `error.retryable` and
  `error.correlationId`, while the provisional `ErrorEnvelope`/`ErrorBody`
  declares neither. This predates CP-01 and affects every WP11 endpoint, so it
  is recorded, not changed here.
- No G0–G5 gate approval, release approval or production deployment is claimed.

## Changed files

- `backend/internal/corporate/infrastructure/postgres_test/overview_test.go`
  (new: guarded opener, target guard test, runtime overview test, key pin)
- `backend/internal/corporate/infrastructure/postgres_test/rls_test.go`
  (guarded opener replaces the implicit DSN default; shared `seedOffering`
  helper)
- `docs/backend/contracts/wp11.openapi.yaml` (compliance enum adds `revoked`)
- `docs/backend/evidence/WP11/CP-01-runtime-verification.md` (this record)

All files are currently untracked or uncommitted in the working tree; no commit
was created.

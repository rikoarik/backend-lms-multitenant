# WP01 Evidence — Identity / Tenancy / Organization (+ live FE connection)

Status: implemented and partially verified. See the [identity delivery and onboarding checkpoint](identity-delivery-in-progress.md), [invitation flow checkpoint](invitation-flow-checkpoint.md), and [live workspace switch evidence](../WP04/free-course-journey-checkpoint.md) for what passed and what remains `NOT_RUN`. G0–G5 remain unapproved.

The following 2026-12-05 evidence used native PostgreSQL 18.6 at `/tmp:5432` under local test authorization. It describes the earlier provisional API, not the current verification-gated flow.

## What the 2026-12-05 run covered

- Real bearer-token sessions: `POST /auth/register`, `POST /auth/sign-in` (+ `/auth/login`
  alias), `GET /auth/me`, `POST /auth/sign-out`, `PATCH /account/workspace`.
- Single-use password reset: `POST /auth/password-reset/request|complete` (raw `devToken`
  only when `LMS_ENV` is not `production`).
- Tenancy: `GET|POST /tenants/check-slug`, `POST /tenants/provision`,
  `GET /account/workspaces`, `GET /tenants/{slug}/members`, `POST /tenants/{slug}/invites`,
  `POST /tenant-invitations/accept`.
- Organization: `GET|POST /tenants/{slug}/branches`.
- Every business write runs inside `db.Pool.Do`: `SET LOCAL ROLE dexotic_app`
  (NOLOGIN/NOSUPERUSER/NOBYPASSRLS) plus transaction-local `app.*` scope, so RLS applies
  to request traffic.
- The Next.js live adapter (`apps/web/lib/api/runtime.live.ts` + `lib/api/live/client.ts`)
  implements the verified WP01 ports and fails closed for every later work package.

## Commands and real results

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test ./...` | EXIT 0 (identity domain+application, tenancy domain+application, httpapi, httpauth) |
| `go test -tags=integration -race ./internal/tenancy/infrastructure/postgres_test/` | EXIT 0 — 3/3 PASS (`1.1s`) |
| `node tools/guard-backend.mjs` | EXIT 0 — `backend guard: OK` |
| `npm run baseline:check` | EXIT 0 — `baseline: OK — 8 specifications unchanged` |
| `npm run verify` | EXIT 0 — `verify:static` guards + typecheck + lint, then 16 files / 166 tests |
| live-runtime typecheck (`runtime.live.ts`) | EXIT 0 |
| `/tmp/wp01-e2e.sh` against `:8099` | EXIT 0 — **41 passed, 0 failed** |

## Migrations

Applied to `dexotic_lms_dev` and `dexotic_lms_test` in order:

1. `000001_foundation.sql`
2. `000002_identity_tenancy_org.sql`
3. `000003_tenant_rls_permissive.sql`
4. `000004_auth_runtime_rls.sql` — runtime role, `memberships.role`, session token /
   workspace columns, `mfa_challenges`, `password_resets`, platform/actor/tenant policies.
5. `000005_branches_platform_write.sql` — forward fix for the policy that provisioning
   needs (see below).

Result on both databases: 21 base tables; 29 policies, 20 of them on RLS-enabled tables
(measured with `information_schema.tables` and `pg_policies`).
The runtime role `dexotic_app` is `rolsuper=off`, `rolbypassrls=off` and owns no table.

## Real RLS verification

`internal/tenancy/infrastructure/postgres_test` now runs as the same `dexotic_app` role the
API uses (the earlier version created a separate test role, which proved less).

- `TestRLSTenantIsolation` — PASS. Tenant A context sees only A's branch; no tenant
  context returns 0 rows; inserting into tenant B under tenant A context is rejected by
  `WITH CHECK`.
- `TestRLSDenyByDefault` — PASS. With no `app.tenant_id`, 0 tenants and 0 branches are
  visible to the runtime role.
- `TestTenantSlugUnique` — PASS. Duplicate slug violates the unique constraint.

## Live end-to-end HTTP verification

`/tmp/wp01-e2e.sh` drives the real Go API over HTTP against the real database. It is 41
assertions across:

- health, register, duplicate-register 409, sign-in, wrong-password 400, missing-token 403;
- `/auth/me` workspace default, empty `/account/workspaces`;
- reserved/available/taken slug checks;
- provisioning tenant + owner membership + first branch;
- server-computed owner modes `manage,teach,learn`, truthful `modules: []` and
  `unreadNotifications: 0`;
- `PATCH /account/workspace` then `/auth/me` persistence;
- branches list and unauthenticated denial;
- invitation creation, cross-account acceptance denied (404, enumeration-safe), accept as
  the bound account, replayed token 409, learner modes `learn`;
- password reset request/complete, old password rejected, new password accepted;
- sign-out 204 and revoked token 403.

## Defect found and fixed during verification

First live provisioning attempt returned `403 access denied`. `INSERT INTO branches` was
blocked by RLS: `000004_auth_runtime_rls.sql` contained `branches_platform_write`, but the
file had been extended after it was applied to the local databases, so the policy was
missing there. `000005_branches_platform_write.sql` adds it forward-only and idempotently;
it was applied to both databases. Provisioning then passed. A fresh database reaches the
same state from `000004` + `000005`.

## Contract

`contracts/openapi/v1.yaml` now describes only the implemented operations above.
ADR-002 remains the original port-mapping record; **ADR-003** records the revision and the
provisional runtime decisions (bearer token, TTLs, mode matrix, invitation/reset token
dev-only delivery, truthful empty modules/notifications, platform-scoped provisioning).

## Current invitation and email verification limits

Go implements verification and recovery through a configured HTTPS delivery gateway.
The public endpoints return generic acknowledgments, not delivery confirmation, and
API startup disables development-token responses. The [current checkpoint](identity-delivery-in-progress.md)
records the missing database, gateway and inbox evidence. Newly registered accounts
still need to verify their email before using the verified-account invitation paths.

Invitation email delivery is separate and is not connected. Bulk import records
invitations without sending email or returning tokens. Single-invitation creation
currently returns a raw token without an environment check. Acceptance by raw token
is a separate path and is not evidence of mailbox verification or invitation delivery.
Real PostgreSQL/RLS and end-to-end testing of the current invitation flow remain pending.
No vendor has been selected and no release gate has been approved.

## Historical web integration regression (2026-12-07)

Chromium exercised a local Next.js live runtime against the Go API and an isolated
PostgreSQL database. The test verifies that an anonymous user can reach the login
form, incorrect credentials are rejected, and a workspace owner can sign in,
open the workspace, see a persisted course, reload, and switch between Manage
and Learn without losing the tenant context. The fixture creates the tenant and
course through the Go API and assigns a learning plan through the platform API.
The browser regression passed against both the development server and a local
production web build sharing an origin with the Go API. The 169 frontend tests,
TypeScript, targeted ESLint, and the live build's check for mock modules passed.

The provisional frontend reuses the existing auth, workspace and learning API
operations. It accepts older workspace responses with `modules: null` as an empty
module list. The live Manage and Teach home routes open the existing course
catalogue, and the live Learn home route opens My Learning. Provider-backed MFA
and password-reset delivery remain outside this verification.

The current ON-02 browser spec separates intercepted UI coverage from real Go
provisioning. The real case needs a verified test owner, unlike the historical
fixture. Use the [current checkpoint](identity-delivery-in-progress.md) for
rerun prerequisites. The older `wp01-e2e.sh` expects both unverified-owner
provisioning and a reset `devToken`; it is not a valid current test.

## Invitation UI slice (2026-12-08)

The owner can now invite a member from the live Members screen, the pending
invitation appears as an `invited` roster row for owner/admin, and the invited
account can verify its address, accept from the workspace list and open the new
workspace without signing in again. Two real-service Playwright tests cover both
legs against Go, disposable PostgreSQL and the local HTTPS inbox sink. External
mail delivery, branch-scoped invitations and a dedicated RLS negative test for
the roster read remain `NOT_RUN`. See
[invitation-flow-checkpoint.md](invitation-flow-checkpoint.md).

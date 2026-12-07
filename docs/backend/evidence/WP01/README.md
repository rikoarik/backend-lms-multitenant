# WP01 Evidence — Identity / Tenancy / Organization (+ live FE connection)

Status: verified for the WP01 scope; does NOT approve G0–G5, vendors, pricing or compliance.

Verified: 2026-12-05 (native PostgreSQL 18.6 at `/tmp:5432`; Docker unavailable,
user-authorized). G0–G5 remain unapproved; every endpoint is `x-provisional: true`.

## What WP01 now delivers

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

## Honest limits

- All operations are provisional; G1 has not reviewed them.
- No email provider: invitation/reset tokens are returned only in non-production.
- `modules: []` and `unreadNotifications: 0` are truthful placeholders for WP02 and the
  notifications work package, not an entitlement model.
- Branding, profile preferences, MFA enrollment and account export/deletion are not
  implemented; the live adapter fails closed for them.
- No production, security-compliance or deployment claim.

## Web integration regression (2026-12-07)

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

To rerun, use a disposable PostgreSQL database with the repository migrations,
the Go API in development mode, and a web server with `tools/select-runtime.mjs`
set to `live`. Set `LMS_PLATFORM_ADMIN_EMAILS` on the API to the fixture admin's
email. With separate API and web origins, configure `LMS_CORS_ORIGINS` on the API
and `NEXT_PUBLIC_LMS_API_URL` on the web build. Set `PW_BASE_URL`,
`PW_API_BASE_URL` (including `/api/v1`), `PW_PLATFORM_ADMIN_EMAIL` and
`PW_PLATFORM_ADMIN_PASSWORD`. Run the Playwright suite from `apps/web`.

```sh
npx playwright test -c playwright.live.config.ts
```

The `ON-02` browser regression creates a workspace through the live setup wizard.
It covers sign-in, the signed-in owner's read-only email, a reserved slug, a
valid slug, and a successful Go response with the workspace and first branch.
The new workspace is then visible in the account list. Billing terms and the
demo activation checklist are outside this flow. The Go API contract and the
database schema are unchanged.

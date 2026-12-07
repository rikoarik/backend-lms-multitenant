# ADR-003 — WP01 contract revision and provisional runtime decisions

Date: 2026-12-05
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2–§5, §7; `contracts/openapi/v1.yaml` is the canonical business API.
Supersedes: the WP01 rows of ADR-002 where they differ (ADR-002 stays as the original mapping record).

## Context

WP01 was implemented end to end (PostgreSQL migrations, Go domain/application/transport,
real bearer-token sessions, live Next.js adapter) and verified against a running API.
The ADR-002 path list was written before implementation and no longer matched the routes
that were built, so the contract was rewritten to describe the shipped slice. Several
decisions needed to be made to make the slice testable without inventing business rules.
Each one below is deliberately narrow, reversible and marked `x-provisional: true` in the
contract.

## Decision — contract revision (implemented endpoints)

`contracts/openapi/v1.yaml` now describes only implemented operations. No endpoint is
documented unless the Go API serves it.

| Area | Operation | Path |
|---|---|---|
| System | health | `GET /healthz`, `GET /api/v1/healthz` |
| System | contract | `GET /api/v1/openapi.yaml` |
| Identity | register | `POST /auth/register` |
| Identity | sign-in (+ alias) | `POST /auth/sign-in`, `POST /auth/login` |
| Identity | session | `GET /auth/me`, `POST /auth/sign-out` |
| Identity | workspace state | `PATCH /account/workspace` |
| Identity | password reset | `POST /auth/password-reset/request`, `POST /auth/password-reset/complete` |
| Tenancy | slug check | `GET|POST /tenants/check-slug` |
| Tenancy | provision | `POST /tenants/provision` |
| Tenancy | workspaces | `GET /account/workspaces` |
| Tenancy | members | `GET /tenants/{tenantSlug}/members` |
| Tenancy | invite | `POST /tenants/{tenantSlug}/invites` |
| Tenancy | accept | `POST /tenant-invitations/accept` |
| Organization | branches | `GET|POST /tenants/{tenantSlug}/branches` |

Changes vs ADR-002: invitation creation moved from
`/tenants/{slug}/members/invite` to `/tenants/{slug}/invites`; invitation acceptance moved
to the actor-scoped `/tenant-invitations/accept`; `PATCH /account/workspace` and
`GET /auth/me` were added; MFA verification is not implemented and is not documented.

## Decision — provisional runtime defaults

These are the minimum choices needed for a working, testable slice. They are not product
policy and must be reviewed at G1.

1. **Bearer token, not a cookie.** Sign-in returns an opaque 256-bit token in the JSON
   body; the browser adapter stores it and sends `Authorization: Bearer`. The server
   persists only the SHA-256 hash. Cookie/CSRF/edge strategy stays with the G1 auth/edge
   ADR; switching later changes the transport, not the domain.
2. **Session lifetime 7 days; reset token 60 minutes, single use.** Both are named
   constants in `internal/identity/application`.
3. **Password policy:** at least 8 characters, at least one letter and one non-letter.
   Server-enforced; the frontend may mirror it for UX only.
4. **Session workspace state is server-side.** `sessions` stores the active tenant,
   branch (`all` or a branch id) and mode (`manage|teach|learn`). The frontend never
   derives workspace modes.
5. **Mode matrix** is computed by `tenancy/domain.ModesForRole`:
   owner/admin → manage+teach+learn; branch_admin → manage+teach;
   instructor/evaluator/moderator/supervisor → teach+learn;
   finance → manage; learner/guardian → learn.
6. **`memberships.role` is the authoritative provisional tenant role.** The finer
   `role_grants` model remains for a later work package; this column keeps authorization
   checks small and auditable until then.
7. **Invitations are email-bound, single-use and expire in 7 days.** Acceptance requires
   the signed-in account's normalized email to match. A mismatch returns 404 rather than
   403 so the API does not confirm that another user's invitation exists.
8. **Raw invitation/reset tokens are returned only in non-production.** No email provider
   is connected. `LMS_ENV=production` suppresses both the invitation token and
   `devToken`; wiring a provider is a separate work package.
9. **Entitlements and notifications are later work packages.** `/account/workspaces`
   truthfully returns `modules: []` and `unreadNotifications: 0`; the contract documents
   that emptiness instead of fabricating module keys.
10. **Tenant provisioning is a platform-scoped transaction** that creates the tenant,
    owner membership, first branch and `tenant.provisioned` outbox event atomically.
    `ownerEmail` must match the signed-in account.
11. **Branding is not configured yet.** The live adapter supplies `accent: null`,
    `accentValid: false`, an inherited foreground and initials derived from the tenant
    name; no tenant colours or logos are invented.
12. **Profile locale/time zone are app defaults** (`id`, `Asia/Jakarta`) in the live
    adapter until profile preferences exist.

## RLS / migration correction (2026-12-05)

While verifying provisioning live, `INSERT INTO branches` failed with SQLSTATE 42501.
`000004_auth_runtime_rls.sql` had gained `branches_platform_write` after it had already
been applied to the local dev/test databases, so the policy was present in the file but
not in those databases. A forward migration, `000005_branches_platform_write.sql`, adds
the policy idempotently; it was applied to both databases and provisioning then passed.
Applied migrations stay append-only; fresh databases reach the same state from
`000004` + `000005`.

## Consequences / rollback

- Removing any provisional operation from the contract and its handler restores the
  previous, smaller surface; no product data migration is required.
- The bearer-token transport can be replaced by provider-backed cookies/OIDC without
  changing domain or repository contracts.
- Returning raw tokens in development must not reach production; the production branch
  already suppresses them, and provider integration will remove the dev path.
- `modules: []`/`unreadNotifications: 0` are temporary truthful values, not an
  entitlement model. WP02 replaces them.

## Open for G1

- Auth edge: cookie vs bearer, CSRF, custom domains, MFA enrollment and lockout.
- Multi-tenant URL scheme (path vs host).
- Role/permission grant freeze and ownership transfer.
- Email, payment, AI and media providers.
- Generated typed client (oapi-codegen candidate) replacing the hand-written adapter.

# ADR-002 — Provisional OpenAPI ↔ FE port identity (WP01, reversible)

Date: 2026-12-04
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2, §7 — contracts/openapi is canonical; FE ports lib/api/ports.ts are provisional view-models.
Sources: PRD FR-02..04, implementation-plan WP01, AGENTS.md §2.2.

## Decision

Extend `contracts/openapi/v1.yaml` with WP01 provisional endpoints mapping existing
`ActionPort` / `SessionPort` methods to REST paths, carrying `x-provisional: true`:

| FE port method | OpenAPI path | Method | Notes |
|---|---|---|---|
| ActionPort.startSignIn | /auth/sign-in | POST | email+password(+tenantSlug hint) |
| ActionPort.verifyMfa | /auth/mfa/verify | POST | challengeId+code |
| ActionPort.requestPasswordReset | /auth/password-reset/request | POST | email only, generic response |
| ActionPort.completePasswordReset | /auth/password-reset/complete | POST | token+password+confirm |
| SessionPort — implied via workspaces screen | /account/workspaces | GET | lists memberships / invitations |
| ActionPort.checkSlug | /tenants/check-slug | POST | {slug} |
| ActionPort.provisionTenant | /tenants/provision | POST | orgName, slug, preset, ownerEmail, branchName |
| ScreenDataPort TN-03 members | /tenants/{slug}/members | GET | slug in path |
| ActionPort.inviteMember | /tenants/{slug}/members/invite | POST | email, role, branch(es) |
| ActionPort.acceptInvitation / decline path | /tenants/{slug}/members/accept | POST | invitationId (decline deferred) |
| ActionPort.saveBranch | /tenants/{slug}/branches | POST | name, code, tz, address |

Schemas remain minimal — explicit fields only, reuse canonical Error schema.
No Prisma/ORM leakage, no BFF, no Flutter, no vendor lock-in.

## What this ADR does NOT do

- Does NOT approve G0/G1, auth provider (A13), plan/pricing, RLS tables, nor typed client generation.
- Does NOT assert approved product rule (e.g., password policy) — ranges are transport guards only.
- Does NOT publish a client SDK — generation will happen via approved tooling at G1/WP01.
- `x-provisional: true` signals that breaking changes are expected before G1 review.

## Future typed client generation

1. Once G1 approves this file (minus provisional endpoints), run an OpenAPI generator
   (oapi-codegen candidate per ADR-001, or approved equivalent) to produce
   `apps/web/lib/api/generated/` and a Go client stub — generated artifacts must never be hand-edited
   (AGENTS.md §2.2).
2. FE port adapters (`runtime.live.ts`) will adapt generated client results to existing
   ScreenPayload view-models — no invented fields, no literal URLs scattered.
3. Branch-scoped APIs: future `/tenants/{slug}/branches/{branchId}/...` variants TBD at WP01 after DB01/DB02.

## Consequences / rollback

- Deleting the provisional paths restores WP00-only spec; `git diff contracts/openapi/v1.yaml` must be reviewable.
- Any implementation starting before approval must remain behind feature isolation and must not allocate real DB tables for non-foundation entities until WP01 migration review (AGENTS.md §5).
- Rollback: revert this file + this ADR; no other artifact depends on x-provisional paths yet.

## Open (still requires G1 approval)

- Auth flow details: session cookie vs JWT continuation, CSRF/CORS strategy, MFA enrollment, lockout math, support for custom domains / cookie scope.
- Multi-tenant URL scheme: path `/tenants/{slug}/...` vs host-per-tenant with slug in header/context — this file uses path for simplicity; final scheme approved at G1 auth/edge ADR.
- Full permission grant strings / RoleKey enum freeze, branch capacity, owner-transfer flow.
- Tooling for token generation (AGENTS.md §3) and OpenAPI compatibility breaking-change check.

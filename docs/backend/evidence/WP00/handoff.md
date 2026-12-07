# WP00 → WP01 Handoff — FE port mapping (provisional, 2026-12-04)

Source: `apps/web/lib/api/ports.ts` (provisional view-model ports, not approved API paths)
Target: `contracts/openapi/v1.yaml` (canonical source for typed clients per AGENTS.md §2/§3)
ADR: `docs/backend/decisions/ADR-002-openapi-identity.md` — all paths x-provisional:true, no G1 approval.

## Current state after WP00-04..05

- ScreenPayloads keys 96 families → view-model only; Go must map after contract review.
- Live runtime `apps/web/lib/api/runtime.live.ts` fails closed — no mock fallback.
- Demo runtime `apps/web/mocks/adapter.ts` is the only fixture consumer (enforced by guard-architecture).
- `contracts/openapi/v1.yaml` skeleton extended with WP01 provisional paths (auth, account, tenancy, org).
- `tools/guard-backend.mjs` enhanced: handler no direct sql, domain no chi/pgx, application no net/http,
  plus provisional marker count check.

## WP01 port → OpenAPI table (provisional)

| FE area | ActionPort / SessionPort / Screen | REST path | Method | OpenAPI schema | Status |
|---|---|---|---|---|---|
| Auth | startSignIn | /auth/sign-in | POST | SignInRequest → SignInResponse | provisional |
| Auth | verifyMfa | /auth/mfa/verify | POST | MfaVerifyRequest → MfaVerifyResponse | provisional |
| Auth | requestPasswordReset | /auth/password-reset/request | POST | PasswordResetRequest → PasswordResetResponse | provisional |
| Auth | completePasswordReset | /auth/password-reset/complete | POST | PasswordResetCompleteRequest → PasswordResetResponse | provisional |
| Account | AU-03 / global header switch | /account/workspaces | GET | WorkspacesResponse{ memberships, invitations } | provisional |
| Tenancy bootstrap | checkSlug | /tenants/check-slug | POST | CheckSlugRequest → CheckSlugResponse | provisional |
| Tenancy bootstrap | provisionTenant | /tenants/provision | POST | ProvisionRequest → ProvisionResponse | provisional |
| Org | TN-03 list members | /tenants/{slug}/members | GET | MembersResponse{ MemberEntry[] } | provisional |
| Org | inviteMember | /tenants/{slug}/members/invite | POST | InviteMemberRequest → TenantMutationResponse | provisional |
| Org | acceptInvitation (decline TBD) | /tenants/{slug}/members/accept | POST | AcceptInvitationRequest → InvitationResponse | provisional |
| Org | saveBranch | /tenants/{slug}/branches | POST | CreateBranchRequest → TenantMutationResponse | provisional |

Fields kept explicit and aligned with existing view-models:
- slug: `^[a-z0-9-]{3,32}$`, email: format email, role: RoleKey, branch: code or id array.
- No float money, no hardcoded pricing/quotas, no CSS literals in Go — AGENTS.md §4/§5.

## What remains NOTRUN / needs G1

- Real Go handler + use-case + domain + RLS migration implementation for DB01/DB02 (WP01).
- Session cookie vs token continuation, CSRF/CORS, MFA enrollment, lockout math, custom-domain cookie scope — ADR at G1 (A13).
- Typed client generation from `contracts/openapi/v1.yaml` (oapi-codegen candidate).
- FE `runtime.live.ts` adapter implementation per endpoint — must fail closed until Go returns verified response.
- Negative tests: RLS, tenant context, branch scope, idempotency, replay protection per AGENTS.md §7 table.

## Guard evidence (recorded 2026-12-04 this run)

- `node tools/guard-backend.mjs` EXIT 0 — OK import boundaries, handler no direct sql, domain no chi/pgx, x-provisional, config lint
- `npm run baseline:check` EXIT 0 — OK 8 specs unchanged
- `npm run verify:static` EXIT 0 — baseline OK, tokens 244 props, guard:tokens OK, guard:architecture OK, guard:routes OK (96 families), typecheck OK, lint OK

## Next authorized scope

WP01 identity/tenancy/org (FR-02,03,04) — after WP00 verified, requires migration + Go modular monolith mapping per mission.

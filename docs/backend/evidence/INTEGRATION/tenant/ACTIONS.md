# Actions — Team Tenant (`saveBranch`, `importMembers`, `toggleChecklistItem`, `declineInvitation`, `updatePreferences`, `revokeSession`, `requestAccountExport`, `requestAccountDeletion`)

Date: 2026-12-07
Team: Team Tenant
Module: `apps/web/lib/api/live/modules/tenant.ts` (`actions`)

Only actions with a real Go endpoint are registered. The composition root spreads
`actionPorts` after its inline stubs, so an unregistered key keeps the honest
`unavailable(...)` behaviour.

## Registered (LIVE_VERIFIED)

| Action | Endpoint | Test |
|---|---|---|
| `saveBranch` | `POST /tenants/{slug}/branches` — body is limited to `code`, `name`, `timeZone`, `address` because `httpapi.DecodeJSON` uses `DisallowUnknownFields` and `createBranchReq` accepts only those. An `id` in the input is reported as `blocked`: there is no branch update endpoint. | `saveBranch posts only the fields the handler accepts`; `saveBranch refuses to fake an edit because no update endpoint exists`; `saveBranch reports a validation rejection without throwing` |
| `requestAccountExport` | `POST /tenants/{slug}/privacy/requests` with `kind=export` and the signed-in user as subject. The success message names the tenant and the real server state (`requested`), never "scheduled". | `requestAccountExport creates a privacy export request for the signed-in user` |

Both actions fail closed without a token (`blocked` / `error`), covered by
`actions fail closed without a session`.

## Not registered (BLOCKED — no endpoint)

| Action | Why |
|---|---|
| `importMembers` | No bulk import endpoint. `ImportMembersInput` carries only `fileName`/`validRows`/`skippedRows`, so there is no row payload to send. (`POST /tenants/{slug}/integrations/csv-jobs` belongs to Team Integrations and needs `kind`/`entity`/`mapping` plus a row preview.) |
| `toggleChecklistItem` | No checklist endpoint; the activation checklist on TN-01 is derived from live counts and is not stored. |
| `declineInvitation` | `internal/tenancy` mounts `POST /tenant-invitations/accept` only; no decline route exists. |
| `updatePreferences` | `internal/identity` exposes `PATCH /account/workspace` (tenant/branch/mode) only; no preference fields. |
| `revokeSession` | No session-listing or session-revocation endpoint exists (sign-out revokes the current token only and takes no session id). |
| `requestAccountDeletion` | The only deletion primitive is the tenant-scoped privacy request, which starts at `requested` and must be verified and executed. `ActionPort` only allows `scheduled | error`, so reporting "scheduled" would be false. |

## Verification (real commands)

| Command | Exit | Output |
|---|---|---|
| `npm --workspace @lms/web run typecheck` | 0 | `tsc --noEmit`, no errors |
| `npx --workspace @lms/web vitest run lib/api/live/modules/tenant.test.ts` | 0 | `Tests 37 passed (37)` |
| `npm --workspace @lms/web run lint` | 0 | `eslint .`, no findings |

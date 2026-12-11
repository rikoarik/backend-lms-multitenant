# Invitation flow checkpoint — owner roster to joined workspace

Date: 2026-12-08
Scope: J02/J03 entry points in the existing web app (FR-02, FR-03). This is a UI-to-database slice against a disposable local stack, not a release gate.

## What changed

- **Go roster (`ListMembers`)**: pending invitations are appended to `GET /tenants/{tenantSlug}/members` as `invited` rows for owner/admin readers only. Expired, accepted, declined and already-member addresses are skipped; a non-manager never reads the invitation table. No branch projection is invented.
- **Live invite action**: `POST /tenants/{slug}/invites` now runs through `lib/api/live/modules/tenant.ts` (`inviteMember`) instead of the inline composition-root stub. It sends email and role only (the handler rejects unknown fields), maps `400` to `validation_error` with the offending field, `403/409` to `blocked`, and states that no email is dispatched.
- **Members screen**: the live dialog disables Branch scope and Note with an explicit reason because the API stores neither. A successful invitation reloads the roster and keeps the confirmation visible (the result state now lives above the data-loading boundary).
- **Workspaces screen**: after accepting an invitation the app session is refreshed before the payload reloads, so the new membership is usable without signing in again. The stale "invitations cannot be listed" copy is replaced by the real empty state.

## Verification (executed)

| Layer | Command | Result |
|---|---|---|
| Go domain/application/HTTP | `go test -count=1 ./backend/internal/tenancy/... ./backend/internal/identity/... ./backend/apps/api` | PASS (tenancy includes the two new roster cases) |
| Web unit/component | `npm --workspace @lms/web run test` | PASS, 472 tests / 35 files |
| Static | `npx eslint .`, `npx tsc --noEmit --incremental false` | PASS |
| Guards | `npm run guard:tokens`, `npm run guard:architecture`, `npm run guard:backend` | PASS |
| Live production build | `NEXT_DIST_DIR=.next-invitation-build npm --workspace @lms/web run build` + `node tools/check-prod-build.mjs` | PASS, no mock/demo modules in the output |
| Browser, real Go + disposable PostgreSQL + local HTTPS inbox | `PW_BASE_URL=http://127.0.0.1:3011 PW_API_BASE_URL=http://127.0.0.1:18082/api/v1 PW_INBOX_DIR=<sink>/inbox PW_CHROMIUM_ARGS='… --single-process' npx playwright test -c playwright.live.config.ts e2e-live/invitations.spec.ts e2e-live/invitations-join.spec.ts --workers=2` | PASS, 2 tests |

Browser evidence:

- Owner: sign-in, provision, Members screen, invite dialog, row appears as `Invited` without a page reload, and `GET /members` returns `{ email, role: "learner", status: "invited" }`.
- Invitee: registration, real verification code read from the local sink inbox, sign-in, invitation card, Accept, membership card appears without re-login, "Open workspace" lands on `/t/{slug}/learn`.
- Both tests must run in separate spec files: this host closes a Playwright browser when a context ends under `--single-process`, so two tests in one file fail at the second `newPage`. The same limitation is already recorded in earlier checkpoints.

## Limits (`NOT_RUN`)

- External email delivery is not connected. The invitation only appears after the recipient verifies the address; this run used the disposable local HTTPS sink.
- Invitation listing requires a verified email by design. Branch-scoped invitations, resend and member suspension still have no endpoint.
- No dedicated PostgreSQL RLS negative test was run for the new roster read; the E2E exercised the real adapter and tenant scope, not concurrent or cross-tenant adversarial cases.
- A pre-existing hydration warning appears on `/auth/sign-in` (framer-motion SSR style). It is unrelated to this slice and reproduces without these changes; no page error occurred in the invitation tests.
- Migration reconciliation, deployment and G0–G5 approval are unchanged and not claimed here.

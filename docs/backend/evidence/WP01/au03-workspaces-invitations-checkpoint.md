# WP01 / AU-03: workspaces & invitations (live slice)

Date: 2026-12-09
Status: workspaces/invitations Decline + Accept **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01–AI-04/AU-02/CM-01/02/04/IN-01/IN-02/AT-01/AT-02. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AU-03` (`/account/workspaces`, `WorkspacesScreen` in `frontend/features/account/WorkspacesScreen.tsx`) uses the registered live loader in `frontend/lib/api/live/modules/account.ts` (`GET /auth/me` + `GET /account/workspaces` + per-membership `GET …/branches` via session, plus `GET /account/invitations` only when `canCreateWorkspace === true`, i.e. the actor is email-verified and provision-capable — mirroring the Go `Workspaces` handler gate). Decline uses the registered live action (`POST /tenant-invitations/{id}/decline`); Accept uses the inline live action (`POST /tenant-invitations/accept {invitationId}`). No Go/OpenAPI change was needed.

Verified flow: a freshly registered recipient is verified through the real inbox path (register → `POST /auth/email-verification/request` → worker → HTTPS gateway → local sink → `inboxCode()` → `POST /auth/email-verification/confirm`), never a direct DB edit. The owner invites the recipient as `learner` via REST (`POST /tenants/{slug}/invites`, 201, `invitationId` returned). In the browser the verified recipient signs in (return to `/account/workspaces`), sees `Workspaces & invitations`, the `No memberships` card, `Invited by Not disclosed as Learner …` (the API returns `invitedBy: ""` for non-members, so the screen honestly says `Not disclosed`), and the `Create workspace` link. Clicking `Decline` sends exactly one browser `POST /tenant-invitations/{invitationId}/decline` (200), shows `Invitation declined. The workspace was not joined.`, and a REST re-read of `GET /account/invitations` confirms the declined invitation is gone (`ListByEmail` filters `declined_at IS NULL`). The owner re-invites (new `invitationId`), the page reloads, and clicking `Accept` sends exactly one browser `POST /tenant-invitations/accept` (200), shows `You joined {name}.`, after which the membership card appears (`Open workspace` button) without signing in again and a REST `GET /account/workspaces` confirms the membership slug. The screen's `Open workspace` navigation itself was asserted only as a visible button in this slice (the accept-then-open journey without re-login is separately covered by `invitations-join.spec.ts`); it was not clicked here.

Denials (REST + page): unauthenticated `GET /account/invitations` and `GET /account/workspaces` → 401/403; the test asserts no `data` on the invitations response (the workspaces response is asserted on status only). An **unverified** account that was invited sees `canCreate: false` and `invitations: []` in `GET /account/workspaces` (the Go handler and the live loader both gate the invitations list on verified email), and the direct `GET /account/invitations` refuses it outright with 403 (`verified email required`). Accept-by-ID likewise requires a verified email in Go (`verified email required to accept an invitation by ID`); accept-by-token (the email-link path) is `NOT_RUN` in these browser specs — `invitations-join.spec.ts` accepts from the workspace list **by ID** and then clicks `Open workspace`, it does not exercise the token path (REST token accepts elsewhere in `workspace.spec.ts` are not a browser path and are not cited as evidence here).

Writes tracking note: the listener records non-GET page requests under `${base}/tenant-invitations/` as `method + pathname`. Each browser action is asserted with exact equality (`toEqual([...])`) — one decline `POST …/{id}/decline`, then (after a reset before the accept phase) one accept `POST …/accept`. The two intentional browser writes are therefore proven exactly-once; REST fixture writes go through the `request` fixture and are not counted.

Iteration note: `pw-au03` failed only on the `Create workspace` locator (`getByRole("button")` — it is a link/`ButtonLink`, not a button); fixed to `getByRole("link", …)`. `pw-au03b` PASS. No product code changed for that failure.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice), delivery sink on `127.0.0.1:18443`. Owners verified via real registration + inbox verification. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `declines then accepts a workspace invitation from Go` (`pw-au03b`) | PASS, 1 test. Iteration: `pw-au03` failed only on the `Create workspace` button-vs-link locator. Sign-in return to `/account/workspaces`. |
| Memberships empty + pending invitation (EN) | PASS. `No memberships`, `Invited by Not disclosed as Learner`, `Create workspace` link visible. |
| Browser Decline | PASS. Exactly one `POST …/tenant-invitations/{id}/decline` (200) → `Invitation declined. The workspace was not joined.` → REST invitations no longer contain the id. |
| Browser Accept (after re-invite) | PASS. Exactly one `POST …/tenant-invitations/accept` (200) → `You joined {name}.` → membership card + `Open workspace` button → REST workspaces contain the slug. |
| Unauthenticated | PASS. 401/403 on both account endpoints; no-`data` asserted for invitations (workspaces asserted on status only). |
| Unverified recipient gate (REST) | PASS. `canCreate: false`, `invitations: []` in workspaces payload; direct `GET /account/invitations` → 403. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Ruang kerja & undangan`, `Buka ruang kerja`, `Tidak ada undangan tertunda`, `scrollWidth ≤ 390`. Screenshot `au03-mobile-id.png`. |
| Abort/retry | PASS. First `GET /account/workspaces` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on `workspace.spec.ts` + `id/account.ts` + `id/reporting.ts`, unit `lib/api/live/modules/account.test.ts` (1 file/11 tests) all PASS.

ID keys added in this slice: `Open workspace` → `Buka ruang kerja`, `Go to workspace` → `Buka ruang kerja`, `Invitation declined. The workspace was not joined.` → `Undangan ditolak. Ruang kerja tidak diikuti.` (in `frontend/lib/i18n/catalog/id/account.ts`), plus the two IN-02 note keys in `id/reporting.ts` from its review. The `You joined {name}.` notice is a dynamic runtime template rendered through `Alert`'s `t()`; no catalog key exists for the interpolated form, so it falls back to English — asserted in EN only, not claimed as localized.

## Remaining limits

- `NOT_RUN`: expired-invitation rendering (`status: "expired"` card with disabled Accept + reason), accepted-invitation card state, workspace switching via `Open workspace`/`Go to workspace` click navigation in this spec (covered by `invitations-join.spec.ts` for learner mode), `Current` badge (depends on app-context active membership), recent-workspaces projection (live loader always returns `recentTenants: []` — no last-used endpoint exists), expired/declined-resend email delivery (no mail provider connected), branch-scoped invites.
- Accept by token (the email-link path) is `NOT_RUN` in these browser specs; `invitations-join.spec.ts` accepts from the workspace list **by ID** (then clicks `Open workspace`), it does not exercise the token path. This spec proves accept/decline **by ID from the workspace list** for a verified recipient.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.

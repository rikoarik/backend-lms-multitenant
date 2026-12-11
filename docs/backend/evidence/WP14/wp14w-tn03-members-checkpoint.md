# WP14-W — TN-03 tenant members

Date: 2026-12-10. Live Chromium proof of the tenant members screen
(TN-03), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`). No G0–G5
gate is approved by this record. One shared UI fix (Button prop
order); no Go/OpenAPI/migration change.

## TN-03 (`live/modules/tenant.ts`, `features/tenant/MembersScreen.tsx`)

- Loader composes exactly one real read: `GET /tenants/{slug}/members`
  (membership-scoped). Role/status come from the server; the endpoint
  returns no branch per member and no last-active time, so the branch
  column/filter are empty with the "Branch assignment is not exposed"
  notice and last-active renders `—`. Pending invitations appear only
  to managers: the owner sees `invited` rows, an invited learner sees
  only active members; a non-member reads 404.
- Invite is wired: `inviteMember` POSTs `{email, role}` only (branch
  scope and note are not sent — the dialog disables them live with
  hints). Server validation is authoritative: bad email 400 "email is
  invalid", ungrantable role (owner/superuser/empty) 400 "role cannot
  be granted by invitation", unknown field 400 "invalid JSON body",
  learner 403, non-member 404. A valid invite returns 201 and the
  member row is durable as `invited` until accepted by token
  (by-id accept 403 is the known gap; token is returned because mail
  is unconnected). Duplicate pending invites are accepted twice by
  the server (two `invited` rows) — recorded, not hidden.
- Bulk import is wired in the action but the UI never parses a file:
  `csvPreview` is empty, the import button submits zero rows and the
  action refuses with "No CSV rows reached the server … Nothing was
  imported." In REST, `POST /members/import` itself works: every row
  reported (created/failed/skipped), empty rows 400 "rows required",
  branch-carrying rows failed `branch_not_supported`, existing-member
  and duplicate-in-file rows skipped, learner 403, non-member 404.
- Suspend has no endpoint: the loader sets
  `suspendDisabledReason: "Suspending a member has no API endpoint
  yet."` and no suspend route exists (probed 404).

## Shared fix — `Button` prop order (`components/ui/controls.tsx`)

First Chromium run exposed a real product bug: `Button` spread
`{...props}` after its computed `disabled`, so any caller passing
`disabled={false}` silently overrode a `disabledReason` — Suspend
buttons rendered enabled and clickable despite "Suspending a member
has no API endpoint yet." Fixed centrally: `{...props}` first, then
computed `type`/`disabled`. The first fix iteration forced
`type="button"` over the sign-in form's `type="submit"` (sign-in
stalled on `/auth/sign-in`); corrected to
`type={props.type ?? "button"}` before the final build. Spec-only
corrections (no assertion weakened): ID-locale locator uses the
visible mobile card (`.last()`) because the desktop table column is
hidden at 390px.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (688 files, 3111 legacy lines over 120)` EXIT 0. |
| REST probe (`probe-tn03.py`) | Fresh tenant `live-tn03-16903ebc`: bad email 400, owner/superuser/empty role 400 "role cannot be granted by invitation", unknown field 400; learner invite 403, learner list 200 (active only, no pending), learner import 403 "owner, admin or branch_admin role required"; non-member 404 on list/invite/import; import mixed rows → summary `{created:1, failed:2, skipped:1, total:4}`, branch row `branch_not_supported`, existing member skipped `already_member`, empty rows 400. |
| Chromium (`tenant-members.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`. First run 1/3 (Suspend enabled bug + hidden-column locator); after the Button fix and rebuild 3/3. Owner: roster with pending email, branch-not-exposed notice, Suspend disabled; Invited filter isolates the pending row; invalid email keeps dialog open with server text; valid invite durable `invited` in REST; CSV preview "0 valid · 0 warning · 0 error", import submits nothing. Learner: active-only roster, Invite disabled. ID locale 390px `scrollWidth ≤ 390`. Zero page errors. |
| Regressions (Chromium) | On the rebuilt bundle, after clearing disposable `identity_rate_limits`: tenant-members+branches+overview **7/8** (TN-01 ID hit sign-in 429), TN-01 ID isolated rerun **1/1**, teach+media **6/6** — effective 14/14 for the touched neighbourhood (limiter not weakened). |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `TnTD-q3zcVaLqD6yHY44a` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Real CSV file parsing/preview in the browser: not wired (the REST
  import endpoint is proven; the UI submits no rows by design).
- Suspend/revoke/role-change endpoints do not exist; disabled states
  are shown, not exercised as saves.
- admin/branch_admin invite ceilings, revoked/expired/suspended row
  rendering (unit-covered), and duplicate-pending-invite dedup on the
  server remain outside this proof.
- No Go/OpenAPI/migration change in this slice.

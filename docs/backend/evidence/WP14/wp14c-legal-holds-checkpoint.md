# WP14-C — TN-09 legal holds (create/list/revoke)

Date: 2026-12-10. Frontend-only slice against the existing Go privacy API
(no Go, OpenAPI, or migration change). Verified in Chromium against Go and
disposable PostgreSQL (`dexotic_be00_live`, canonical migrations 1–31) on the
live stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=66zSpfTerm1ebe_Jv0QJe`). No G0–G5 gate is
approved by this record. The Go anonymizer in this build is the provisional
stub: delete execution records the call and completes; no subject data is
actually deleted.

## What changed

- Types/ports/client (`types.ts`, `ports.ts`, `tenant.client.ts`):
  `LegalHoldVM`/`LegalHoldCreateInput`/`LegalHoldRevokeInput` and
  `PrivacyPayload.legalHolds`/`legalHoldsUnavailable`/
  `legalHoldDisabledReason` (optional, demo rows unaffected); `createLegalHold`/
  `revokeLegalHold` ports and client calls `GET/POST
  /tenants/{slug}/privacy/legal-holds` and `POST
  .../legal-holds/{id}/revoke` (GET returns the array itself).
- TN-09 loader (`tenant.ts`): legal holds are a third `Promise.allSettled` read
  isolated from requests/retention (a holds failure sets
  `legalHoldsUnavailable` and an explicit “Could not load legal holds…” note;
  the requests+retention sections stay available; both-fail still fails
  closed). Mapping gates `canRevoke` on the privacy grant **and** `active`.
  Review flags now also offer re-approval from `blocked_legal_hold`
  (`canApprove` includes that state) because Go's state graph only allows
  `blocked_legal_hold → in_review` — there is no direct execute from the held
  state, and `canReject` stays `verifying|in_review` only.
- Actions (`tenant.ts`): `createLegalHold` mirrors Go `NormalizeHold` —
  reason required (≤1000 chars server-side) and `user` scope requires a
  subject ID, both client-side `validation_error` with zero POST; tenant-wide
  holds omit `subjectUserId`; success reports the honest stub effect (“blocks
  deletion execution … exports are unaffected”). `revokeLegalHold` requires a
  trimmed reason (zero POST otherwise) and reports the kept audit row.
  `403/409→blocked`; no-session → `blocked` with zero calls.
- Screen (`PrivacyScreen.tsx`): legal-holds card renders only for live rows
  (`legalHolds` present; demo renders none) — `Active`/`Revoked` badges,
  scope/placed/subject line, reason and revoke reason, count badge, and
  distinct empty/unavailable states. Create form (`#privacy-hold-scope`,
  `#privacy-hold-subject` for user scope only, `#privacy-hold-reason`) with a
  disabled-reason button without the grant. Revoke behind `ConfirmDialog`
  (`#privacy-revoke-reason`, destructive) with per-row in-flight guard;
  `reload()` on `saved|queued|recorded`.
- Demo parity: runtime action stubs and mock adapter actions return `blocked`
  (“runs on the server … unavailable in this demo”); demo payload unchanged.
- i18n (`catalog/id/tenant.ts`): static ID keys for the holds card, empty/
  unavailable/disabled strings, scope labels, subject errors, place/revoke
  actions and reasons, `{scope} · placed {createdAt} · subject {subject}`.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `tenant.test.ts` + `account.test.ts` **84/84 PASS**: TN-09 re-approval case (held delete: `canApprove:true`, `canReject/canExecute:false`, `processing`/`Blocked Legal Hold`); holds mapping with grant-gated `canRevoke`; holds-403 isolation (`legalHoldsUnavailable:true`, requests/retention intact, note present); create tenant (trimmed reason, no subject key)/user (subject sent)/empty-reason/missing-subject = `validation_error` zero POST; revoke trimmed reason + honest kept-row message; empty revoke reason zero POST; `403→blocked`; no-session create/revoke = `blocked`. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` (`next typegen && tsc --noEmit`) EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (666 files, 3116 legacy lines over 120)` EXIT 0. |
| Live build | `NEXT_DIST_DIR=.next-live-wp07-tn05 NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web run build` EXIT 0, `BUILD_ID=66zSpfTerm1ebe_Jv0QJe`; web restarted on `:3032` with `NEXT_DIST_DIR=.next-live-wp07-tn05` (`web-wp14c.log`), `/` → 200, API `/api/v1/auth/me` → 403 anon. (An early restart without `NEXT_DIST_DIR` served the stale `.next` build and browser sign-in 404'd; corrected and re-proven on the final build.) |
| Chromium (`privacy-holds.spec.ts`) | **2/2 PASS** on the final build: (1) tenant hold placed from TN-09 (`{scope:"tenant",reason}` 201, no `subjectUserId`) → REST active row + `Active` card; API delete request approved to `in_review`, first execute while held → 200 `blocked_legal_hold`, retry → 409, TN-09 card shows `Blocked Legal Hold` with no Execute button and an Approve (re-approval) button; revoke with empty reason refused client-side (zero POSTs), then reason → 200, REST row inactive with `revokeReason:"Matter closed"`, card `Revoked`; re-approval (`blocked_legal_hold → in_review`) → execute 200 `completed` (stub — asserts only that the hold no longer blocks); zero page errors. (2) ID locale (`lms.locale=id`) at 390px renders `Penahanan hukum` / `Tempatkan penahanan hukum` / revoke button with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `privacy-admin.spec.ts` + `privacy-export.spec.ts` + `branding.spec.ts` + `account.spec.ts` **8/8 PASS** on the same build (auth rate limits cleared on the disposable DB between spec runs, per established procedure; limiter not weakened). |

## Honest limits (NOT_RUN / out of scope)

- Stub anonymizer: `completed` after revocation means the stub recorded the
  call and wrote nothing — never presented as actual subject deletion.
  Production wiring `FailClosedAnonymizer→503` remains `blocked`.
- Non-export execution: delete/rectify/guardian rows are listed for review;
  only export execute and held-delete re-approval are offered in this build.
  Guardian-evidence verification is out of scope (approve uses membership).
- Scope coverage: the Chromium proof drives a tenant-wide hold; a user-scoped
  hold and the “exports unaffected” property are unit/Go-tested but not
  separately browser-proven.
- Support-ticket workflow is WP14-D (TN-10 read already exists).
- Consent/guardian records: no endpoint; TN-09 renders them absent rather
  than defaulted. Retention finals remain provisional narrow-only pending G1.
- Double-click single-POST and abort/retry: per-row in-flight guard and
  disabled-while-busy are unit/screen-level; the Chromium proof drives the
  happy paths without forcing a double-submit race.

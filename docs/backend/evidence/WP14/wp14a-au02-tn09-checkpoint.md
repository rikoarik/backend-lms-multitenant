# WP14-A — AU-02 own-export read-back + TN-09 partial-failure hardening

Date: 2026-12-10. Frontend-only slice against the existing Go privacy API
(no Go, OpenAPI, or migration change). Verified in Chromium against Go and
disposable PostgreSQL (`dexotic_be00_live`, canonical migrations 1–31) on the
live stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=u4SSts_0ysT3Qc62VX1El`). No G0–G5 gate is
approved by this record. The Go export sink remains the provisional stub:
a request is recorded and read back, no file is produced or delivered.

## What changed

- AU-02 (`frontend/lib/api/live/modules/account.ts`): the profile loader now
  reads the caller's own latest export from
  `GET /tenants/{slug}/privacy/requests` in the active workspace (single-
  membership fallback mirrors `pickMembership`), filtered client-side by
  `kind === "export" && subjectUserId === me.id` — `requestedBy` is never used
  as the filter. State mapping: `completed → ready`,
  `rejected → denied`, everything else
  (`requested|verifying|in_review|executing|blocked_legal_hold`) `→ queued`
  — a legal hold is resumable (`blocked_legal_hold → in_review` in
  `domain/privacy.go`), so it is not a denial. The read is fully
  failure-isolated: any failure (including a `403`) yields no badge and never
  sinks profile/preferences/sessions.
  `AccountProfilePayload.exportRequest` union gained `"denied"`.
- `ProfileScreen.tsx`: in-flight guard on **Request export** (`exporting`
  state + `loading={exporting}`), because the idempotency key is
  `Date.now()`-based and a double-click would mint a second row. Stale
  "no endpoint" copy replaced with the real recorded-request wording.
- TN-09 (`tenant.ts`): `Promise.all` → `Promise.allSettled` over the requests
  and retention reads. The loader fails closed only when **both** reject;
  a single failure renders the available section with an explicit gap note
  (three static strings, so ID catalog keys stay static), a retention
  explanation instead of invented windows, and an "Export requests
  unavailable / not an empty record" empty-state instead of a false empty.
- ID catalogs: the three static TN-09 notes, retention-unavailable,
  export-unavailable and non-export-count strings, and the replaced AU-02
  alert copy (`frontend/lib/i18n/catalog/id/tenant.ts`,
  `account.ts`). Line-length fixes use string concatenation so the exact
  i18n keys are unchanged; `tools/line-length-baseline.json` pruned (12
  resolved entries).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `account.test.ts` + `tenant.test.ts` **65/65 PASS**: latest-own-export selection (`in_review → queued`, other subjects and delete rows excluded), rejected latest → `denied`, privacy-list `403` isolation leaving profile intact, TN-09 retention-`403` keeps requests, requests-`403` keeps retention and does not claim empty, both-`403` rejects `denied`. |
| Workspace typecheck | `tsc --noEmit --skipLibCheck` EXIT 0. |
| Line guard | `npm run guard:lines -- --prune` → `OK (664 files, 3119 legacy lines)`; plain guard then EXIT 0. |
| Live build | `NEXT_DIST_DIR=.next-live-wp07-tn05 NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web run build` EXIT 0; web restarted on `:3032`, `/` → 200, API `/api/v1/auth/me` → 403 anon. |
| Chromium (`privacy-export.spec.ts`) | **2/2 PASS** on the final build (`pw-wp14a-final.log`): (1) owner provisions a workspace via API, signs in through the UI, clicks **Request export** — exactly the monitored `POST …/privacy/requests` returns `201` with `kind:"export"`, success copy names the workspace, reload shows the `queued · requested …` badge, REST confirms the created row (`state:"requested"`, subject = caller), TN-09 `/t/{slug}/settings/privacy` lists the request and Go retention windows (`AI chat transcripts`, `90 days`); zero page errors, no writes beyond sign-in/workspace activation/privacy-requests. (2) A fresh workspace with zero privacy rows renders the true-empty export state with retention windows still shown. |

## Honest limits (NOT_RUN / out of scope)

- Verify/execute admin UI (WP14-B): Go endpoints exist, the TN-09 panel
  stays disabled with its reason; executing an export still hits the stub
  sink (job ref only, no artifact/download).
- Live `denied` badge: mapping is unit-proven; no Chromium case drives a
  Go `rejected` row through the profile. `blocked_legal_hold` is `queued`
  (resumable), unit-proven in `account.test.ts`.
- Consent/guardian policy records: no endpoint exists; TN-09 renders them
  absent rather than defaulted. Retention finals remain provisional
  (narrow-only) pending G1.
- Learner profile read-back live: NOT_RUN as a separate Chromium case. The
  Go privacy list is membership-scoped, not admin-only: non-staff callers
  receive rows they requested or that name them as subject
  (`service.go` ListRequests). The client `subjectUserId === me.id` filter
  is load-bearing because the server also returns rows the caller merely
  requested for another subject; that case is unit-proven (requested-by-me /
  subject-other row never becomes the badge), and any list failure is
  failure-isolated by unit test.

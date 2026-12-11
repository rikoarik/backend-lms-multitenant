# WP14-O — EX-01/EX-02 exam sessions + incidents

Date: 2026-12-10. Live Chromium proof of the examination workspace
(EX-02 incident lifecycle; EX-01 scheduling was already proven in
`workspace.spec.ts`) against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`,
final `BUILD_ID=61lPMT5GFEZ54gXrOUr9L`). No G0–G5 gate is approved by
this record. One small frontend error-mapping fix in this slice; no
Go/OpenAPI/migration change.

## EX-02 (`runtime.live.ts` exam actions, `features/exams/screens.tsx`)

- Go (assessment): `GET|POST /tenants/{slug}/learning/exam-sessions`,
  `POST …/exam-sessions/{id}/incidents`,
  `GET …/exam-incidents`, `POST …/exam-incidents/{id}/decision|accommodation`
  (`handler.go:69-74`; `CanManageExams` = owner/admin/instructor,
  `domain/assessment.go:49`). Sessions `state` is derived from the
  window vs the server clock (`scheduled|live|closed`, `canceled`
  sticky); incidents list `ORDER BY occurred_at DESC` with per-incident
  `history` (`reported(focus_change)`, `accommodation_granted`,
  `decision:dismiss|uphold`).
- Record (learner/client-signal path, REST only — no frontend UI):
  enrolled learner `focus_change` 201 `open`; bad signal (`webcam`) 400
  “unsupported incident signal”, negative duration 400
  “duration must be between 0 and 21600 seconds”, future `occurredAt`
  400 “incident time is not valid”; unenrolled owner 403 “an active
  enrollment in this course is required”; signals limited to
  `connection_loss|focus_change|network_flap`.
- Decide/grant (`service_evaluation.go`): decision validation
  (value/reason ≥8) runs before the state check — bad value 400 even on
  a decided incident; a second decision 409 “has already been decided”.
  Accommodations accumulate onto `accommodationMinutes` and are allowed
  on `open` and `reviewed` but refused on `dismissed` 409 “a dismissed
  incident cannot receive an accommodation”; expiry must be future
  (400) and minutes 1–120 (400).
- Frontend fix (this slice): `scheduleExamSession` /
  `decideExamIncident` / `grantExamAccommodation` in
  `runtime.live.ts` previously wrapped the API call in `withSession`,
  which converts `ApiError`→`PortError` and discards the HTTP status
  `mutationFailure` needs — Go 400/409 surfaced as a generic
  “could not be recorded”. The three actions now call `liveApi`
  directly so `400→validation_error` (server message verbatim) and
  `403|409→blocked` (server message verbatim) reach the `ResultAlert`.
  Spec-only fixes: real fixture `poolId` for the learner-schedule
  refusal (zero UUID is refused 400 before the role check), refill the
  decision reason after the post-decision reload (empty reason 400s
  before the conflict check), `.first()` for the strict-mode duplicate
  expiry text (alert + static card copy), and a browser-local wall
  time for post-review expiry (`asRfc3339` parses `datetime-local` as
  local time; a UTC-sliced value lands in the past ahead-of-UTC).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (680 files, 3111 legacy lines over 120)` EXIT 0; new spec + edited actions within limit (pre-existing legacy lines untouched). |
| Chromium (`exam-incidents.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=61lPMT5GFEZ54gXrOUr9L`. Fresh tenant seeded via REST (course publish, open offering, approved question+pool, session, learner invite accept-by-token, owner enroll-by-email): learner records `focus_change` 201; bad signal/negative duration/future time 400; unenrolled owner record 403; learner REST lists/decide/grant/schedule (real pool) all 403; non-member second owner 404 on lists/decide. Owner UI `/t/{slug}/exams/incidents?id=…`: grant 15 min POST 200 → “15 extra minutes granted.” + REST minutes 15; past expiry POST 400 with server text visible; uphold decision → “Incident reviewed.” + REST `reviewed`/`decision:uphold`; re-decision POST 409 “has already been decided”; post-review grant +5 → REST minutes 20, history `reported, accommodation_granted, decision:uphold, accommodation_granted`. Second `connection_loss` incident dismissed 200, grant-on-dismissed REST 409, minutes stay 0. Zero page errors. |
| Chromium learner path (same spec) | Invited learner denied error state in browser on `/exams/sessions` (pools authoring-role refusal surfaces first) and `/exams/incidents` (“examination workspace requires an instructor or administrator”); ID locale 390px `scrollWidth ≤ 390`; zero page errors. |
| Regressions (Chromium) | Combined 6-file run hit disposable-DB identity rate limits (429s, limiter not weakened): the already-passing `exam-incidents` 3/3 stood. Isolated reruns after clearing `identity_rate_limits` on the disposable DB: `reports` 3/3 + `tenant-modules` 3/3 (6/6), then `platform-plans` 2/2 + `branding` 2/2 + `account` 1/1 (5/5). Effective coverage 14/14. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `61lPMT5GFEZ54gXrOUr9L` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- No frontend UI exists to record incidents: learner recording is a
  REST/client-signal path only, so the browser record path is `NOT_RUN`.
- Instructor-role exam paths were not exercised (owner proven; Go
  `CanManageExams` also admits admin/instructor). `network_flap`
  signal not recorded (only `focus_change`/`connection_loss` probed).
- Session `live`/`closed` derived states and capacity/registration
  counts were not browser-proven; pool-insufficient scheduling
  (“question count exceeds the approved pool” 400) is REST-known, not
  browser-proven this slice. EX-01 scheduling itself remains proven in
  `workspace.spec.ts` and was not repeated.
- No Go/OpenAPI/migration change in this slice (frontend error-mapping
  fix + spec only).

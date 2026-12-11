# WP14-AD — Assessment rules LR-07 live proof

Date: 2026-12-10. Live Chromium proof of the assessments screen
(LR-07: attempts, time limit, pool, question count, pass score,
result release), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, served `BUILD_ID=RCOmymo5m8tnL4ectC4zG`). No G0–G5
gate is approved by this record. No OpenAPI/migration/Go change; one
frontend error-surfacing fix (below).

## Contract found by live probing (before any mock)

The Go contract is correct and complete; probing a draft assessment
(`live-ad-a1b98dc8`, course 630ca01c…, assessment 801b3b6a…) proved:

- `PUT .../assessments/{id}/rules` with
  `{courseId, poolId, title, attemptsAllowed, timeLimitMinutes,
  questionCount, randomize, passScore, release, allowedResources,
  aiRestriction}` → 200, values durable on read-back.
- Validation 400s with Go's own messages: question count over the
  approved pool ("the question count exceeds the approved pool"),
  pass score 0 ("the pass score must be a percentage between 1 and
  100"), attempts 11 ("attempts must be between 1 and 10").
- `POST .../assessments/{id}/publish` requires `{reason, confirm}`:
  `confirm:false` → 400 "publishing must be confirmed", short reason
  → 400 "a publish reason is required", valid → 200 `published`.
- Post-publish save → 409 "published assessment rules are
  immutable; create a new assessment instead"; re-publish → 409
  "this assessment is already published".
- Denials: learner 403 ("editing assessments requires an authoring
  role" / "assessments require an authoring or evaluation role"),
  non-member 404 ("tenant not found") on list, get, rules, publish.

## Frontend fix (product)

`saveAssessmentRules` in `frontend/lib/api/runtime.live.ts` wrapped
the Go save call in `withSession`, which converts any `ApiError` to a
`PortError` carrying only the generic fallback — so `mutationFailure`
never saw the 400/409 and Go's validation messages were masked
behind "The assessment rules could not be saved." (the same class of
bug fixed for grading in WP14-AC). The direct `liveApi` call now
lets `mutationFailure` surface Go's message verbatim
(`validation_error` for 400, `blocked` for 403/409). Session loading
keeps its `withSession` wrapper.

The LR-07 screen exposes no assessment-publish control (and no
create-assessment control), so publication in the proof is a REST
fixture step; the screen's published state (validation checklist
"Published rules are immutable", table badge, seeded values) and the
409 refusal on a further save are exercised through the UI.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (owner workspace, published tenant-visible
course, approved essay 10 + single-choice 5 questions in one pool,
draft assessment attempts 1 / 30 min / count 2 / pass 50 / manual,
learner invited/accepted by token):

- **Save:** owner changes attempts 1→2, time limit 30→45, question
  count 2→1, pass score 50→60, release manual→after-close and saves
  through the UI → `PUT .../rules` 200, success alert "Rules saved
  for AD assessment ….", REST read-back
  `{draft, 2, 45, 1, 60, after_close}` durable.
- **Validation surfaced:** question count 3 → PUT 400 with "the
  question count exceeds the approved pool" visible in the UI;
  pass score 0 → PUT 400 with "the pass score must be a percentage
  between 1 and 100"; REST read-back unchanged after both.
- **Published immutability:** assessment published via REST, page
  reloaded shows "Published rules are immutable" with the saved
  values (45), a further save (time limit 90) → PUT 409 with "published
  assessment rules are immutable" visible; REST read-back still
  `{published, 45}`.
- **Denials:** learner 403 and non-member 404 on assessments list,
  pools list, rules PUT and publish POST (REST); learner UI shows
  "You do not have access to this area" with Go's authoring-role
  message.
- **ID locale:** assessments screen at 390px (`lang=id`, "Asesmen"
  visible, `scrollWidth ≤ 390`). Zero page errors in both tests.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `lib/api/live/modules/{sectors,platform,tenant,account}.test.ts` (141) + `features/learning/learning.test.tsx` (14) = **155/155 PASS**. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0 (live runtime). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing legacy overruns remain in `frontend/mocks/learning.ts` (7 lines). |
| Baseline specs | `npm run baseline:check` → `OK — 8 specifications unchanged`. |
| Chromium (`learning-assessments.spec.ts`, new) | **2/2 PASS** on served `BUILD_ID=RCOmymo5m8tnL4ectC4zG` (live bundle rebuilt for this slice). LR-07 save + Go 400s surfaced + published 409 immutable + learner denial; ID 390px no overflow. |
| Regression (Chromium) | `workspace.spec.ts` “starts and submits an assessment without exposing unreleased scores” **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains `RCOmymo5m8tnL4ectC4zG` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- LR-07 rest: assessment creation and publication have no control on
  this screen (REST-only seeding; no UI publish proof), pool
  switching beyond the seeded single pool, randomize / allowed-
  resources / AI-restriction editing (not exposed by the screen).
- LR-08 assignment editor remains a separate unproven surface
  (audit next); LE-02/03/08/09 learner screens likewise.
- No OpenAPI/migration/Go change in this slice.

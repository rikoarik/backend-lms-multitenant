# WP14-AH — LE-04 lesson player completion live proof

Date: 2026-12-10. Live Chromium proof of the learner lesson
player completion path (previously only a REST fixture step in
WP14-AF), against Go and disposable PostgreSQL (canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`). Served bundle
`BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/OpenAPI/migration
change needed — the existing live loader/action already compose
the Go contract honestly). No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (published tenant course: two text lessons +
one quiz-kind lesson, one open self-paced offering, enrolled +
unenrolled learners accepted by token):

- **REST contract probe first** (`probe-ah.py`, slug
  `live-ah-86e1b6f6`): unenrolled player/progress 404 "you are not
  enrolled in this offering"; enrolled player 200 with outline
  (3 lessons) and progress `{0,3,0,"Not started"}`; unknown lesson
  404 "the lesson is not part of the published version"; non-member
  player/progress 404 "tenant not found"; missing lessonId 400
  "lessonId is required"; quiz-kind complete 403 "lesson
  completion requires verified activity"; quiz view (complete:false)
  200 with progress unchanged; text completion 200 → `{1,3,33,
  "In progress"}`, repeat idempotent; second text lesson → `{2,3,66}`.
- **LE-04 complete L1 via UI:** `lessons/start` resolves to Lesson
  one; body renders; "Not started" badge; clicking "Mark lesson
  complete" posts the real progress POST 200.
- **Reload durable:** explicit lesson URL shows the lesson with
  "Completed", progress "In progress", and the complete button
  disabled.
- **LE-04 complete L2 via UI:** outline/explicit navigation to
  Lesson two, complete via UI → REST `my-learning` durable
  `{completed:2,total:3,percent:66,label:"In progress"}`.
- **Quiz gate:** quiz-kind lesson shows "Lesson completion requires
  verified activity for this lesson." and no complete button.
- **Unenrolled UI denial:** second learner opening `lessons/start`
  sees the honest error state carrying Go's "you are not enrolled
  in this offering" with no complete button.
- **Denials (REST):** unenrolled player/progress 404, non-member
  player/progress 404, missing lessonId 400, unknown lesson
  progress/player 404, quiz complete 403.
- **ID locale:** player at 390px (`lang=id`, heading visible,
  `scrollWidth ≤ 390`). Zero page errors in all tests.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`learner-player.spec.ts`, new) | **3/3 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). |
| Regression (Chromium) | `workspace.spec.ts` "starts and submits an assessment without exposing unreleased scores" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Offline queue / pending-completion sync (player honestly states
  no offline queue in this build), media-block completion evidence,
  bookmarks/seconds-only progress through the UI, 100% course
  completion through the player (quiz lesson blocks self-complete
  by design), and certificate issuance (covered by WP14-P).

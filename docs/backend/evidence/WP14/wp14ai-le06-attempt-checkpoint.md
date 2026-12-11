# WP14-AI — LE-06 learner attempt live proof

Date: 2026-12-10. Live Chromium proof of the learner assessment
attempt UI (start → answer → save → reload → submit), against Go
and disposable PostgreSQL (canonical migrations 1–31) on the live
stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`). Served bundle
`BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/OpenAPI/migration
change needed — the existing live loader/actions already compose
the Go contract honestly). No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (published course, open offering, enrolled +
unenrolled learners, approved essay (10pt) + single-choice (5pt)
pool, published assessment attemptsAllowed 2 / 30min / manual
release, plus a draft assessment):

- **REST contract probe first** (`probe-ai.py`, slug
  `live-ai-cea7c251`): enrolled get-before 200 with `attempt:null`,
  empty paper; unenrolled get/start 403 "an active enrollment in
  this course is required"; non-member get/start 404 "tenant not
  found"; draft and unknown assessment 404 "assessment not found";
  start 201 in-progress with server deadline, resume returns the
  same attempt id; get-by-id other learner 403 "this attempt
  belongs to another learner"; save valid 200 with `autosavedAt`,
  answers + flag durable; bad option 400 "answer option is not
  part of the question"; duplicate value 400; two values on
  single-choice 400 "question accepts only one answer"; foreign
  question 400; duplicate question 400; save by other learner 403;
  submit 200 `submitted` (attempt projection keeps scores null
  until release — privacy by design, objective auto-score waits in
  the DB, not the learner DTO); save/submit after submit 409 "this
  attempt is no longer in progress"; second attempt 201
  (attemptNumber 2), third start 409 "no attempts remain for this
  assessment"; result 200 enrolled / 403 unenrolled.
- **LE-06 start via UI:** not-started state shows "Not started" and
  the Start attempt button; clicking posts the real start (201) and
  opens the paper (essay prompt + choice options), state
  "In progress".
- **Answer + save via UI:** essay text entered, correct radio
  selected, first question flagged → review counts "Answered: 2" /
  "Flagged: 1"; Save answers PUT 200 with "Answers saved." receipt.
- **Reload durable:** essay value, checked option, flag, and review
  counts (`Question 1: flagged`) restored from the server paper.
- **LE-06 submit via UI:** Submit attempt POST 200 → "View result"
  link, "Submitted" badge, essay/radio disabled; REST read-back of
  `GET .../attempt` shows submitted attempt with durable answers
  and flag.
- **Denials (REST):** unenrolled get/start 403; other learner
  get-by-id/save 403; non-member 404; draft/unknown assessment 404;
  bad option/two-choice/foreign-question save 400; save/submit after
  submit 409. Unenrolled learner also sees the honest UI error state
  carrying Go's enrollment message with no Start button.
- **ID locale:** attempt at 390px (`lang=id`, heading visible,
  `scrollWidth ≤ 390`). Zero page errors in all tests.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`learner-attempt.spec.ts`, new) | **3/3 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). |
| Regression (Chromium) | `workspace.spec.ts` "starts and submits an assessment without exposing unreleased scores" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Timer-expiry browser path (server marks attempt expired lazily on
  read/write; no attempt was aged to expiry in the UI), exhausted-
  attempts UI surface (REST 409 proven; the start button after
  exhaustion was not driven in the browser), multiple-choice /
  true-false / short-answer / numeric answer variants beyond the
  probed essay + single-choice, randomized paper draw ordering,
  and LE-07 release variants (pending/withheld release covered by
  WP14-AC, not re-proven here).

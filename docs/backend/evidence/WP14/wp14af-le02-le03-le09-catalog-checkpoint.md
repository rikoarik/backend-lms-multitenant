# WP14-AF — LE-02 catalog + LE-03 offering/enroll + LE-09 progress live proof

Date: 2026-12-10. Live Chromium proof of the learner catalog,
offering detail, and progress screens, against Go and disposable
PostgreSQL (canonical migrations 1–31) on the live stack (API
`127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`).
Served bundle `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend product,
Go, OpenAPI, or migration change was needed in this slice — the
existing live loaders already compose `GET .../learning/my-learning`
honestly). No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (published tenant-visibility course with two
required lessons, two open `self_paced` offerings, two learner
members accepted by token):

- **REST contract probe first** (`probe-af.py`, slug
  `live-af-a12405c2`): self-enroll 201 with server enrollment;
  enrolling another learner 403; self-invite 403; bad action 400;
  non-member enroll/progress/my-learning 404 "tenant not found";
  unenrolled progress 404; duplicate enroll 409; enrolled progress
  (1 of 2 lessons) → `my-learning` enrollment `progress{completed:1,
  total:2, percent:50, label:"In progress"}` durable; the second
  offering stays in `discovery` while the enrolled one is in
  `offerings`.
- **LE-02 before enrolling:** learner sees "No enrolled courses in
  this filter." and both offerings under Eligible discovery with a
  "View offering" link to the enrollment offering — no invented rows.
- **LE-03 self-enroll:** offering shows "Not enrolled"; clicking
  Enroll posts the real enrollment (`POST` 201 observed) and the
  screen reloads to enrolled with "Open course" and the enrollment
  notice; no second sign-in.
- **LE-02/LE-09 at 50%:** after completing lesson 1 of 2 (REST
  fixture step — the player completion path is LE-04, out of scope),
  LE-02 shows "Self paced · 50%" / "In progress"; the status filter
  (Not started) honestly hides the row, back to In progress shows it
  again. LE-09 metrics show courses 1, inProgress 1,
  "Courses with all lessons complete" 0, row "1 of 2 lessons · 50%",
  and the withheld-grades note. Certificates metric is demo-only
  (live loader emits no invented count).
- **Denials (REST):** enroll-other 403, self-invite 403, `dance`
  action 400, non-member enroll/progress/my-learning 404, unenrolled
  progress 404, bad-lesson progress 404, duplicate enroll 409.
- **ID locale:** LE-02 at 390px (`lang=id`, "Kursus & penelusuran",
  `scrollWidth ≤ 390`). Zero page errors in both tests.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime). |
| Line guard | EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`learner-catalog.spec.ts`, new) | **2/2 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild needed; no product code changed). |
| Regression (Chromium) | `workspace.spec.ts` "starts and submits an assessment without exposing unreleased scores" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Prerequisite/invite-only discovery gating beyond the probed open
  offerings, waitlist/full-capacity enroll outcomes, and the LE-04
  player completion path itself (progress here was a REST fixture
  step). Course completion at 100% on LE-09 and certificate issuance
  remain covered by WP14-P, not re-proven here.

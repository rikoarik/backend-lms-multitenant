# WP14-T — LE-01 learner home + LE-05 learner schedule

Date: 2026-12-10. Live Chromium proof of the learner home (LE-01)
and learner schedule (LE-05), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=4lUe-uPYMdts2YqqWhZGz`). No G0–G5
gate is approved by this record. One narrow frontend routing fix;
no Go/OpenAPI/migration change.

## LE-01 / LE-05 (`live/modules/learner.ts`, `features/learner/screens.tsx`)

- LE-01 loader composes exactly two real reads in parallel:
  `GET /tenants/{slug}/learning/my-learning` and
  `GET /tenants/{slug}/learning/calendar` (both membership-scoped;
  non-member my-learning 404 "tenant not found" — REST-proven). No
  aggregate home endpoint exists and none is invented.
- Courses render only from enrolled enrollments (the API's
  `enrollments` list, not the broader `offerings`/`discovery`
  projections); each card shows the course title, assessment/enrolled
  state, and the server progress percent bar. The learner probe
  completed the single lesson via the player outline id (progress
  POST on the offering with the real lesson id), so the home renders
  the server's 100% completed state rather than an invented one.
- Resumes stay empty by design: the my-learning projection carries
  no pointer to the next incomplete lesson, and the loader does not
  derive one. Weekly activity stays "not metered yet" — no
  time-series endpoint exists, so no seeded history is invented.
  The AI companion rail on the home reads AI-01 context only.
- LE-05 renders the same calendar grouped by ISO date with the
  "Assessment" type label for exam-session events and the policies
  copy; unmeasured states stay explicit.
- Routing fix (same root cause as WP14-S): the `/t/{slug}/learn`
  page wrapped `LearnerHomeScreen` in `WorkspaceLanding
  area="learning"`, which in live mode redirects to
  `/t/{slug}/learn/courses` — the nav "Home" link
  (`navigation.ts` → `${base}/learn`) could never reach the home
  it names. Wrapper removed from the learn page only; the sibling
  `/overview` landing wrapper untouched.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (685 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| REST probe (`probe-learn.py`) | Fresh tenant passed fully: empty my-learning first (learner 200 all-empty, non-member 404); published course v1 + open self-paced offering 201; question/pool/exam (+2d) 201; owner enrolls learner by email 201; player outline exposes the real lesson id (progress on the course id correctly 404s); learner completes the lesson (200) → my-learning enrollment `enrolled` at 100%; learner calendar shows the scheduled exam event. |
| Chromium (`learner-home.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=4lUe-uPYMdts2YqqWhZGz` on first run (enrolled learner home shows "Welcome back, Learn learner", continue-learning empty text at 100% completion, course table row, upcoming exam task; schedule groups the exam by day with Assessment/Scheduled/Policies; unenrolled ID locale home at 390px `scrollWidth ≤ 390`). Zero page errors in all tests. |
| Regressions (Chromium) | Combined run (learner-home + teach + media + calendar + certificates + exam + reports + tenant-modules, 24 tests): 18 failed on disposable-DB identity rate limits (429s at sign-in, limiter not weakened). Isolated reruns after clearing `identity_rate_limits`: learner+teach **6/6**, media+calendar **6/6**, certificates+exam **6/6**, reports+tenant-modules **6/6** — effective coverage 24/24. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `4lUe-uPYMdts2YqqWhZGz` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Partial progress (e.g. 0% with lessons remaining, resume
  pointers) not browser-proven — proof used the completed state;
  resume stays empty by design regardless.
- Assignment-deadline calendar tasks in the upcoming list are
  REST-known (calendar projects deadlines) but only the
  exam-session event is browser-proven here.
- The `/overview` landing wrapper keeps its live redirect to
  `/learning/courses`; whether it too should render its screen is
  a separate product decision left `NOT_RUN`.
- No Go/OpenAPI/migration change in this slice.

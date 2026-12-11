# WP14-S — LR-14 teaching overview

Date: 2026-12-10. Live Chromium proof of the teaching overview
(LR-14), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=0jkS8g3hh5juqkeTjLCKD`). No G0–G5
gate is approved by this record. One narrow frontend routing fix;
no Go/OpenAPI/migration change.

## LR-14 (`live/modules/teach.ts`, `features/learning/screens-records.tsx`)

- Loader composes exactly two real reads in parallel:
  `GET /tenants/{slug}/learning/courses` and
  `GET /tenants/{slug}/learning/calendar` (both membership-scoped;
  non-member 404 "tenant not found" on each — REST-proven). There is
  no aggregate dashboard endpoint and none is invented.
- Metrics count only what those reads return: assigned courses
  (list length for this branch/role scope), published courses
  (`status == published`), upcoming sessions (scheduled calendar
  events from now onward, capped at six). "Awaiting evaluation"
  stays `—` with the honest definition "the API exposes no
  cross-course ungraded count" — the evaluation queue card likewise
  renders its empty text and links to the per-assessment gradebook
  routes instead of fabricating rows.
- Course table maps title/owner, state badge, version (`v1` or
  "Unpublished"), sections/lessons, updated date; upcoming rows show
  the calendar event title/start/timezone with an "Upcoming" badge.
  The learner account reads the same composed surfaces (courses and
  calendar are membership reads, not staff-only).
- Routing fix (root cause, found by the first failing run): the
  `/t/{slug}/teach` page wrapped `TeachOverviewScreen` in
  `WorkspaceLanding area="authoring"`, which in live mode redirects
  to `/t/{slug}/learning/courses` — so the nav "Overview" link
  (`navigation.ts` → `${base}/teach`) could never reach the overview
  it names, in either fresh-provision or returning sessions. The
  wrapper was removed from the teach page only; the sibling
  `/learn` and `/overview` landing wrappers were left untouched.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (684 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| REST probe (`probe-teach.py`) | Fresh tenant passed fully: empty courses/calendar first (owner audiences 2/1/1, learner empty), non-member courses+calendar 404; create course 201 draft → draft PUT 200 (1 section/1 lesson) → publish 200 `v1`; second private draft course 201; question 201 + pool 201 + exam session (+2d window) 201; owner and learner courses read both courses (1 published, 1 draft), calendar shows the scheduled exam event for both roles. |
| Chromium (`teach-overview.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=0jkS8g3hh5juqkeTjLCKD` after the routing fix (first run 2 failed / 1 passed exposed the `WorkspaceLanding` redirect; fix is product code above, not a spec weakening). Owner `/t/{slug}/teach` shows "Welcome back, Verified", assigned count 2, both course titles, evaluation-backlog empty text, exam title under Upcoming. Learner overview reads the same surfaces. ID locale at 390px, `scrollWidth ≤ 390`. Zero page errors in all tests. |
| Regressions (Chromium) | Combined run (teach+media+calendar+certificates+exam+reports+tenant-modules, 21 tests): 6 passed, 15 failed on disposable-DB identity rate limits (429s at sign-in, limiter not weakened). Isolated reruns after clearing `identity_rate_limits`: teach+media **6/6 PASS**, exam-incidents **3/3 PASS**, reports+tenant-modules **6/6 PASS**. Effective coverage 21/21 (calendar+certificates passed in the combined run before the limiter tripped). |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `0jkS8g3hh5juqkeTjLCKD` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Assignment-deadline and live-session calendar events were not
  seeded; only the exam-session event type is browser-proven in the
  upcoming list (the loader maps both `live` and deadline events to
  the same "Upcoming" row shape).
- The `—` awaiting-evaluation metric and empty evaluation queue are
  honest by design (no cross-course endpoint); per-assessment
  gradebook queue depth is out of scope for this screen.
- Instructor-role scoping (courses assigned to a non-owner
  instructor, branch-restricted scopes) was not exercised — owner
  and learner reads are proven.
- Whether `/learn` (LearnerHome) and `/overview`
  (TenantOverview) should keep their `WorkspaceLanding` redirects
  in live mode is a separate product decision left `NOT_RUN`; only
  the teach navigation target was corrected.
- No Go/OpenAPI/migration change in this slice.

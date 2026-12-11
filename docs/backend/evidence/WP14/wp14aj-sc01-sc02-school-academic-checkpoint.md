# WP14-AJ — SC-01/SC-02 school academic + roster live proof

Date: 2026-12-10. Live Chromium proof of the school academic-year
(SC-01) and class roster (SC-02) screens, against Go and disposable
PostgreSQL (canonical migrations 1–31) on the live stack (API
`127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`).
Served bundle `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/
OpenAPI/migration change needed — the existing sectors live loaders
already compose the Go contract honestly; both screens are
read-only, with no create controls). No G0–G5 gate is approved by
this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (school preset tenant; draft year 2026/2027 →
planned term Semester 1 → year open → term active; class Grade 7A
capacity 1, Room 7A, subject Mathematics; learner + instructor
memberships; roster learner + teacher):

- **REST contract probe first** (`probe-aj.py`, slug
  `live-aj-cf54a19d`): empty academic 200 with empty arrays;
  unknown class roster 404 "class not found"; empty year name 400
  "academic year name is required"; inverted year dates 400 "academic
  year end must not be before start"; year 201 draft; term 201
  planned; activating term under draft year 409 "an active term
  requires an open academic year"; year transition open 200; term
  transition active 200; term dates outside year 400 "term dates
  must fall inside the academic year"; class 201; empty roster 200;
  learner academic 403 "school academic data requires a staff
  grant"; instructor (teacher) academic/roster 200; non-member 404
  "tenant not found"; learner year-create 403 "academic year
  changes require an administrator grant"; learner roster 403
  "roster requires a staff grant"; roster add learner/teacher 201
  `active`; second learner at capacity 409 "class is at capacity";
  bad roster role 400 "role must be learner or teacher".
- **SC-01 via UI:** heading "Academic year", year label 2026/2027,
  term row Semester 1 with 2026-07-01 → 2027-06-30 window and
  Active badge, class list Grade 7A with Homeroom placeholder, Room
  7A, 1/1 occupancy, Mathematics subject.
- **SC-02 via UI:** heading "Roster", metrics learners 1 / teachers
  1, members table with learner row (Learner/Active) and teacher
  row (Teacher/Active); REST read-back `learnerCount: 1` and both
  member ids durable.
- **Denials (REST + UI):** learner academic/roster 403, non-member
  404, learner year-create 403, unknown class 404, empty/inverted
  year 400, second learner at capacity 409, bad role 400. Learner
  UI shows the honest staff-grant denial on both screens (SC-02
  loader composes academic first, so the roster screen carries the
  academic staff-grant message; REST roster 403 proven separately)
  with no class data rendered.
- **ID locale:** SC-01 at 390px (`lang=id`, heading "Tahun ajaran"
  visible, `scrollWidth ≤ 390`). Zero page errors in all tests.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`school-academic.spec.ts`, new) | **3/3 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). |
| Regression (Chromium) | `workspace.spec.ts` "reads school academic structure and class roster from Go" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Creation flows have no UI controls (SC-01/SC-02 are read-only
  screens), so year/term/class creation, transitions, and roster
  adds are REST-proven only, not browser-driven. Homeroom-teacher
  assignment rendering (DTO sends empty string when unassigned →
  "—" placeholder), branch-scoped classes, transferred-member
  history, and the at-capacity roster notice variant remain
  `NOT_RUN` in the browser. SC-03 attendance entry (WP14-AB),
  SC-04/05/06/07 records (WP14-AB), and HE-01/02/03 remain separate
  slices.

# FE10 dispatch — school & higher education (SC-01..SC-07, HE-01..HE-03)

Dependencies: FE06 (exams), FE08 (live), FE09 (commerce).

## Scope
Ten families across K-12 (SC) and higher-education (HE) presets. The same codebase serves both; the
differences are configuration (terms, classes, homerooms vs semesters, credit units, GPA), never forks.

## Families
| ID | Route | Deliver |
|---|---|---|
| SC-01 | `/t/[slug]/school/classes` | class/homeroom list, roster, homeroom teacher, capacity |
| SC-02 | `/t/[slug]/school/timetable` | weekly timetable, period grid, room/teacher conflicts |
| SC-03 | `/t/[slug]/school/attendance` | daily attendance, present/absent/late/excused, correction with reason |
| SC-04 | `/t/[slug]/school/report-cards` | term report card, subject grades, comments, publish gate |
| SC-05 | `/t/[slug]/school/guardians` | guardian link, consent, visibility scope, revoke |
| SC-06 | `/t/[slug]/school/enrollment` | admission/enrollment pipeline, document checklist, decision |
| SC-07 | `/t/[slug]/school/terms` | academic year, term dates, holidays, promotion rules |
| HE-01 | `/t/[slug]/he/programs` | program, curriculum map, prerequisite graph |
| HE-02 | `/t/[slug]/he/credits` | credit units, GPA scale, transcript draft |
| HE-03 | `/t/[slug]/he/sections` | section/course-offering, instructor assignment, waitlist |

## Behavior rules
- Attendance correction requires a reason ≥8 characters and appends to an audit trail; never overwrites.
- Report cards: draft until an authorized publish; a published card is immutable and carries a version.
- Guardian access is scoped to linked learners only; revoking a link removes visibility immediately.
- Enrollment decisions require a reason; documents are metadata only (no upload provider).
- Timetable conflicts are detected (teacher double-booked, room double-booked) and block saving.
- Promotion rules are configuration, not hardcoded; the UI states the rule in effect.
- HE GPA uses a configured scale; the UI never computes a final GPA client-side without a stated formula.
- Transcript is a draft until published; no official document is generated (no PDF provider).

## Tests / evidence
- Vitest: attendance reason, guardian scope isolation, report-card immutability, timetable conflict,
  enrollment reason, promotion rule source, GPA scale from config, transcript draft-only.
- Playwright SC-03, SC-04, HE-02 at 1440/1024/390; one h1, no overflow, screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, preset-driven terminology, no provider/PDF call.

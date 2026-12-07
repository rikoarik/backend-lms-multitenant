# FE04 fixture specification (synthetic, pre-implementation)

Deterministic shapes for `apps/web/mocks/learning.ts`. Fixed clock: `2026-12-03T09:00:00+07:00`.
Nusantara (school preset) is the primary tenant; Aurora (training center) is used for cross-tenant tests.

## Courses

| id | title | status | version | sections | lessons | owner |
|---|---|---|---:|---:|---:|---|
| c_algebra | Algebra foundations | published | 3 | 3 | 12 | Sari Wulandari |
| c_science | Science practicals | draft | 1 | 2 | 7 | Sari Wulandari |
| c_leadership | Leadership essentials | published | 2 | 2 | 6 | Rani Prameswari |
| c_onboarding | New staff onboarding | archived | 4 | 3 | 10 | Bagus Hartono |

A course detail includes: objective, locale, visibility, prerequisite, completion rule, last saved,
published version and a validation summary (missing captions, empty section, broken prerequisite).
Published versions are immutable; editing opens a draft.

## Builder blocks

Lesson blocks: heading, paragraph, image (alt required), video (captions required), PDF, audio,
embed (allowlist), quiz reference. Autosave states: idle/saving/saved/error. Preview is read-only.

## Offerings

| id | course | mode | cohort | schedule | capacity | enrolled | status |
|---|---|---|---|---|---:|---:|---|
| off_algebra_jkt | Algebra foundations | instructor_led | JKT-2026-A | 2026-12-08 → 2027-01-30 | 30 | 24 | scheduled |
| off_science_bdg | Science practicals | self_paced | — | open | 100 | 12 | draft |
| off_algebra_full | Algebra foundations | cohort | BDG-2026-C | 2027-01-05 → 2027-03-01 | 25 | 25 | full |

## Enrollments

States: invited, waitlisted, enrolled, withdrawn, revoked, expired. Waitlist order is deterministic.
Revocation requires a reason and keeps the audit record.

## Question bank

| id | type | subject | difficulty | usage |
|---|---|---|---|---|
| q_linear_1 | single_choice | Algebra | easy | 4 assessments |
| q_linear_2 | multi_choice | Algebra | medium | 2 |
| q_fraction_1 | numeric | Algebra | medium | 3 |
| q_science_1 | short_answer | Science | hard | 1 |

Import preview: columns type/prompt/answer/points; row 3 invalid answer; row 5 points non-numeric.

## Assessments

Rules: attempts (1–3), time limit (server-authoritative copy), pool selection, randomization, pass
score, result release (immediate/after close/manual), allowed resources, AI restriction. Invalid
states: pool smaller than question count, pass score > total points, missing release policy.

## Assignments

Rubric rows: criterion, weight (must sum 100), levels. Deadlines with timezone. States: draft/open/
closed. Late policy is explicit.

## Evaluation queue

Submissions: attempt id, learner (synthetic), course, submitted at, status (ungraded/in_review/graded),
incident flag. Detail shows answers, rubric scoring, feedback draft, and a reason field for grade changes.

## Gradebook

Rows: learner × assessment. States: not submitted, submitted, graded, published, revised, withheld.
Publishing/revising requires a reason; history is append-only. Incident review links to EX-02.

## Calendar / announcements

Events: class, assessment window, live session, deadline. Announcement editor with audience and
preview; no auto-send in the demo.

## Media

Assets: uploading, processing, ready, failed, quarantined, archived. Show quota before upload,
captions/transcript status, and a retry disabled with a reason when no worker exists.

## Certificates

Template: name, issuer, criteria, validity. States: eligible, issued, revoked, pending. PDF generation
is provider-dependent and disabled with a reason.

## Instructor overview

Queues: ungraded submissions, upcoming live sessions, assessments closing soon, learner messages (count
only). Branch scope narrows the queue; no other branch's learners.

## Cross-tenant / scope tests

- Nusantara instructor must not see Aurora courses/rosters.
- Branch instructor sees only their branch offerings.
- Learner cannot reach authoring routes (denied).
- Published version cannot be edited; new draft required.
- Rubric weights summing to ≠100 block save with field error.
- Grade revision without reason is rejected.

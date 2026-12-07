# FE10 fixture specification — school & higher education (synthetic)

Fixed clock: `2026-12-03T09:00:00+07:00`. School preset: Nusantara. HE preset: Aurora.

## School (SC)

| ID | Fixture |
|---|---|
| SC-01 classes | `cls_7a` "Grade 7A" (homeroom Sari, 28 learners, room 204), `cls_8b` "Grade 8B" (Bagus, 26) |
| SC-02 timetable | Mon–Fri period grid, periods 1–8; conflict: Sari booked in 7A and 8B at period 3 on Tuesday; room 204 double-booked Thursday period 5 |
| SC-03 attendance | 2026-12-03: present 24, absent 1, late 2, excused 1; corrections require a reason ≥8 chars and append to audit |
| SC-04 report cards | Term 1 draft for 7A; subject grades, comments; publish requires all subjects graded; published cards are immutable v1 |
| SC-05 guardians | Nadia linked to Dimas only; consent recorded; revoking removes visibility; another guardian's ward is not listed |
| SC-06 enrollment | Applicants: 3 with document checklists (complete/incomplete/missing); decision requires a reason |
| SC-07 terms | Academic year 2026/2027, Term 1 2026-07-13 → 2026-12-18, Term 2 2027-01-12 → 2027-06-11; promotion rule from config |

## Higher education (HE)

| ID | Fixture |
|---|---|
| HE-01 programs | `prog_cs` "BSc Computer Science" with curriculum map; `prog_bus` "BBA"; prerequisite graph edge CS101 → CS201 |
| HE-02 credits | 120 credit units total; GPA scale 4.0; transcript draft only (no official PDF); grade points table from config |
| HE-03 sections | `sec_cs101_a` (instructor Maya, 40/45, waitlist 2), `sec_cs101_b` (Dewi, 45/45, waitlist 5) |

## Rules

- Attendance correction requires a reason ≥8 characters; the original stays in history.
- Report card draft → published is explicit; published is immutable and versioned.
- Guardian scope: only linked learners; revoke removes access immediately.
- Timetable conflicts block saving and name the conflicting teacher/room.
- Promotion rules and GPA scale come from configuration, never hardcoded in the screen.
- Transcript is a draft; no PDF provider exists.

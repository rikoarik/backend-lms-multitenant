# FE10 acceptance — school & higher education (SC-01..SC-07, HE-01..HE-03)

Dependencies: FE06 (exams), FE08 (live), FE09 (commerce).

## Global acceptance
- [ ] 10/10 families implemented as real screens with list/detail/state variants.
- [ ] Thin route files import feature components only; routes match `screen-registry.json`
      (`/school/academic`, `/school/roster`, `/school/attendance`, `/school/report-cards`,
      `/school/guardians`, `/school/tuition`, `/guardian`, `/university/academic`,
      `/university/offerings`, `/university/grades`).
- [ ] Preset-driven terminology: school vs university wording comes from configuration, not forks.
- [ ] Terms, promotion rules and GPA scale are configuration values, never hardcoded in a screen.
- [ ] Attendance correction requires a reason ≥ 8 characters, appends to history, never overwrites.
- [ ] Report card is draft until an authorized publish; a published card is immutable and versioned.
- [ ] Guardian access is scoped to linked learners; revoking removes visibility immediately.
- [ ] Enrollment/tuition decisions require a reason; documents are metadata only (no upload provider).
- [ ] Timetable conflicts (teacher/room double-booking) block saving and name the conflict.
- [ ] Transcript is a draft; no official PDF is generated.
- [ ] Tenant + branch isolation; a guardian never sees another guardian's ward.
- [ ] Token-only styling; no raw colours/px; no hardcoded fees or grade scales.
- [ ] One h1; labelled controls; loading/empty/denied/error states.
- [ ] No horizontal page overflow at 1440/1280/1024/768/390/360.
- [ ] Vitest covers attendance reason, guardian scope isolation, report-card immutability, timetable
      conflict, enrollment reason, config-sourced promotion rule/GPA, transcript draft-only.
- [ ] Playwright covers SC-03, SC-04, HE-03 at 1440/1024/390.
- [ ] `npm run verify`, full `npm run test:e2e`, live build (no markers), demo build (26 markers).
- [ ] Independent review PASS; evidence README truthful.

## School families
- **SC-01 academic** — academic year, terms, classes and subjects; class → homeroom teacher, room,
  capacity. Create/validate a term (start < end, no overlap in the same year).
- **SC-02 roster** — learners and teachers, class placement, transfer with reason; a learner appears in
  exactly one homeroom.
- **SC-03 attendance** — daily log per class; present/absent/late/excused counts; correction dialog with
  reason and append-only history.
- **SC-04 report-cards** — per-learner subject grades, comments, publish gate (all subjects graded),
  immutable published version, reopen requires a reason.
- **SC-05 guardians** — guardian ↔ learner links, verification state, consent, revoke with reason.
- **SC-06 tuition** — invoice, payment record, receipt reference, aging buckets; no card data.
- **SC-07 guardian portal** — linked child only: attendance, published results, tuition summary.

## Higher-education families
- **HE-01 academic** — study program, semester, curriculum map, prerequisite graph.
- **HE-02 offerings** — SKS/credit units, offering sections, lecturer assignment, roster capacity.
- **HE-03 grades** — semester grade report, lock/correction with reason, CSV exchange preview.

## Evidence required
- `docs/frontend/evidence/FE10/README.md` with per-family table, boundaries, commands/results,
  screenshots (`sc-03-attendance`, `sc-04-report-cards`, `he-03-grades` per responsive project),
  limitations.
- Independent reviewer findings and verdict in `review.md`.

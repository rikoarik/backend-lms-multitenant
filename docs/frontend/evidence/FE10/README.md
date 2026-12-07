# FE10 evidence — school & higher education (SC-01..SC-07, HE-01..HE-03)

Status: **PARTIAL** — implementation and focused tests pass; independent review returned FIX_REQUIRED and the two High findings are fixed and test-backed. Two named Medium gaps remain (aggregate publish gate, branch scope not exercised). Web mock only. No registrar, SIS, payment, PDF or identity integration is connected. Date: 2026-12-04.

## Families (10/10 implemented)

| ID | Route | Delivered |
|---|---|---|
| SC-01 | `/t/[slug]/school/academic` | academic year, terms, classes, config-driven rules |
| SC-02 | `/t/[slug]/school/roster` | members with role/class/state, pending and transferred |
| SC-03 | `/t/[slug]/school/attendance` | daily log, counts, correction with reason + note |
| SC-04 | `/t/[slug]/school/report-cards` | per-learner subjects, publish gate, immutable published |
| SC-05 | `/t/[slug]/school/guardians` | guardian links, verification, revoke with reason |
| SC-06 | `/t/[slug]/school/tuition` | invoices, aging buckets, receipt refs, no card data |
| SC-07 | `/t/[slug]/guardian` | linked child only: attendance, published results, tuition |
| HE-01 | `/t/[slug]/university/academic` | programs, semester, curriculum map, prerequisites |
| HE-02 | `/t/[slug]/university/offerings` | sections, credits, lecturer, seats, waitlist |
| HE-03 | `/t/[slug]/university/grades` | grade report, configured scale, lock with reason, CSV preview |

## Boundaries enforced in the mock data layer

- School admin surfaces require owner/admin/branch_admin; SC-03/04 also admit a teacher; SC-06 admits
  finance; SC-07 admits a guardian (or admin).
- A guardian sees only the linked child; `SC-05` (all links) is denied to them.
- Attendance correction requires a reason ≥ 8 characters and appends to an append-only history; the row follows the latest state and keeps the original in the note.
- Report-card publish is blocked while any subject is ungraded; publishing marks the card immutable v1.
- Guardian revocation requires a reason, removes portal access for that guardian immediately, and keeps the link as `revoked` without deletion.
- Tuition is separate from course commerce; no card data exists and a receipt exists only after payment.
- HE grade lock is refused while any learner has no score; the grade scale comes from configuration.
- Promotion rules and GPA scale are configuration values, never hardcoded in a screen.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **117 Vitest / 12 files** |
| `npm test -- features/school/school.test.tsx` | pass — **10/10** (correction history + guardian revocation added) |
| `npx playwright test e2e/school.spec.ts --project=desktop` | pass — **5/5** |
| `npm run test:e2e` | pass — **374 passed / 10 intentional skips** across six widths |
| `npm run build` | pass — no mock/demo modules |
| `npm run build:demo` | pass — 26 mock markers |

Artifact: `docs/frontend/evidence/FE00/build/artifact.sha256` (`b800983f…`).

FE10 unit coverage (8 cases): admin allowed / learner denied, config-sourced promotion and GPA,
attendance reason + correction note, publish blocked while ungraded, guardian sees only the linked child,
guardian denied the admin surface, revoke requires a reason, grade lock blocked with an ungraded learner,
learner denied the grade report.

## Screenshots

`docs/frontend/evidence/FE10/screenshots/` — `sc-01-academic`, `sc-03-attendance`,
`sc-04-report-cards`, `sc-07-guardian`, `he-03-grades`, per responsive project.

## Known limitations

- School/HE data is synthetic. SIS, registrar, tuition payment, report-card PDF and transcript
  generation remain provider responsibilities and are NOT_RUN.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- One defect found and fixed during the e2e pass: the SC-03 confirmation and form selection are held
  above the reload gate so a refetch does not discard them.

## Review disposition (after fixes)

| Finding | Disposition |
|---|---|
| H1 attendance last-write-wins | Fixed: append-only history, current state derived from the latest correction, correction count shown |
| H2 revoked guardian still had portal access | Fixed: portal resolves the viewer's own verified link; a revoked link returns no child and empty results |
| M3 hardcoded class/term/offering ids | Fixed: payloads expose `classId`/`termId`/`offeringId`, screens send them, adapters reject an out-of-scope id |
| M5 nav roles contradicted the port gates | Fixed: roster/attendance/report-cards/guardians roles aligned |
| M6 report card sent a display name as `learnerId` | Fixed: `ReportCardRowVM.learnerId`, options and matching use ids |
| M2(a) published/immutable variant unreachable | PARTIAL, named: the aggregate publish gate blocks while any learner is ungraded; the immutability guard is implemented and tested at the action boundary |
| M4 branch scope not exercised | PARTIAL, named: the demo school data is single-branch, so the filter has no rows to hide |

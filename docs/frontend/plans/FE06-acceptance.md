# FE06 acceptance — advanced examination / CBT (EX-01..EX-02)

Dependencies: FE04 (assessment authoring), FE05 (learner attempt).

## Global acceptance
- [ ] 2/2 families implemented as real screens with list/detail/state variants.
- [ ] Thin route files import feature components only.
- [ ] Access: admin/instructor for EX-01; authorized evaluator (and admin) for EX-02; learner denied.
- [ ] Tenant + branch isolation; a session outside the branch scope returns `denied`.
- [ ] No biometric, webcam, microphone, face or keystroke capture; connection loss is labelled non-biometric.
- [ ] Timer/eligibility are described as server-authoritative; no client reset or extension is claimed.
- [ ] Token-only styling; no raw colors/px; no hardcoded business data.
- [ ] One h1; labelled controls; loading/empty/denied/error states.
- [ ] No horizontal page overflow at 1440/1280/1024/768/390/360.
- [ ] Vitest covers window overlap, eligibility denial, accommodation reason, decision reason, no biometric fields.
- [ ] Playwright covers EX-01 at 1440/1024/390 and EX-02 desktop.
- [ ] `npm run verify`, full `npm run test:e2e`, live build (no markers), demo build (26 markers).
- [ ] Independent review PASS; evidence README truthful.

## EX-01 sessions
Table of sessions with course, window, timezone, pool, question count, capacity/registered, eligibility,
state (scheduled/live/closed/canceled), accommodations count. Create form validates title, window order,
overlapping window for the same cohort, positive capacity, pool size >= requested questions, explicit
timezone. Eligibility denial is typed and explained; no seat is reserved. States are labelled; a canceled
session is never joinable.

## EX-02 incidents
Monitor list with learner, assessment, signal type (connection loss / focus change), time, state
(open/reviewed/dismissed), accommodation. Detail shows the signal, non-biometric label and decision
history. Accommodation grant requires a reason >= 8 characters and a future expiry; an expired
accommodation cannot be granted again. Decision (dismiss/uphold) requires a reason. No learner behaviour
is fabricated and no recording exists.

## Evidence required
- `docs/frontend/evidence/FE06/README.md` with per-family table, boundaries, commands/results, screenshots
  (`ex-01-sessions`, `ex-02-incidents` per responsive project), limitations.
- Independent reviewer findings and verdict in `review.md`.

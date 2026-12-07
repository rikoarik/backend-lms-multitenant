# FE05 acceptance — learner experience (LE-01..LE-12)

Dependency: FE04. Refer to `FE05-fixtures.md`, `app-flow.md` learner flows, `DESIGN.md`.

## Global acceptance
- [ ] 12/12 families implemented as real screens, not PendingScreen placeholders.
- [ ] Thin route files import feature components only.
- [ ] Learner-only access gate: `learner` (and permitted guardian view where specified) allowed; instructor
      preview read-only; unrelated roles denied with a typed error.
- [ ] Tenant + branch isolation; no another learner's attempt, grade, certificate or profile.
- [ ] No fixture imports outside demo runtime/tests; no provider/payment/AI/live call.
- [ ] Token-only styling; no raw colors, px typography, font-family or hardcoded business data.
- [ ] One h1 per page; labelled controls; loading / empty / denied / error / offline states.
- [ ] No page-level horizontal overflow at 1440/1280/1024/768/390/360.
- [ ] Vitest covers access, isolation, timers, withheld grades, revoked certificates, public verification.
- [ ] Playwright covers LE-01, LE-04 player/offline, LE-06 attempt submit, LE-07 withheld, LE-12 token.
- [ ] `npm run verify`, full `npm run test:e2e`, live build (no markers), demo build (26 markers) pass.
- [ ] Independent review PASS; evidence README truthful.

## Per family
### LE-01 learner home
Continue max 2 with resume; tasks (assessment closing, assignment due, live); 7-day activity chart with
unit/timezone; my-courses table with progress and grade only when published; empty state with authorized
discovery, no fake score.

### LE-02 my learning / discovery
Enrolled list (in progress/completed/not started); eligible discovery; free/public, invitation-only and
prerequisite-locked entries distinct; locked action explains the prerequisite.

### LE-03 offering detail
Instructor, mode, schedule, duration, capacity, access duration, price/visibility distinction, refund
policy. States: not enrolled, free confirmed, invitation required, full/waitlist, denied. Enrollment is
server-authoritative; no success is fabricated.

### LE-04 player
Video with captions/transcript, PDF, audio, text, embed; outline sections/completion; locked lesson shows
prerequisite; offline banner shows last synced and pending completion; no answer key in practice content.

### LE-05 schedule
Upcoming live, open assessment window, ended live, canceled class. Localized time + timezone; join
eligibility stated; no live token/secret.

### LE-06 assessment attempt
Instructions (5 questions, 30 min server-authoritative, one attempt, allowed resources, AI disabled).
States: not started, in progress with autosave, reconnecting with timer continuing, expired, submitting,
submitted. Refresh cannot reset timer. Submit review lists answered/unanswered/flagged.

### LE-07 result
Released: score 80/100, per-question feedback, history. Withheld: score hidden, release policy stated.
Pending: submission received, grading incomplete. Withheld/pending never rendered as zero.

### LE-08 assignment
Prompt, rubric, deadline, file rules. States draft/submitted/returned/resubmitted/late. Upload disabled
with reason; no fake upload success.

### LE-09 progress
Completion by course, published grades only, certificate eligibility. Empty state when no activity.
Withheld grade is not zero.

### LE-10 certificates
Issued (date, verification token), pending (rule not met), revoked (reason). Download disabled with reason
when no PDF provider.

### LE-11 notifications
Unread assessment closing/live reminder/grade released; email/in-app preferences; quiet hours; empty state.

### LE-12 public verification
Valid token: holder, course, issue date, status, issuer. Expired/revoked/not-found distinct; minimum data;
no account, email or other learner data.

## AI panel shell
Context label, quota, sources, stop/retry, feedback. Exam/live/restricted show reason and disable send.
No auto-send and no fabricated answer. Full AI flows belong to FE07.

## Evidence required
- `docs/frontend/evidence/FE05/README.md` with per-family table, boundaries, commands/results, screenshots,
  limitations. Screenshots: LE-01, LE-04, LE-06, LE-07, LE-09, LE-12 per responsive project.
- Independent reviewer findings and verdict in `review.md`.

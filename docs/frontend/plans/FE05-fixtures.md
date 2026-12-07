# FE05 fixture specification (learner experience, synthetic)

Fixed clock: `2026-12-03T09:00:00+07:00`. Primary learner: Dimas Aryo (Nusantara + Aurora memberships).

## Learner home (LE-01)

- Continue learning (max 2): Algebra foundations (offering JKT-2026-A, 7/12 lessons, next lesson
  "Linear equations", resume), Leadership essentials (3/6, next "Feedback models").
- Tasks: Quiz 3 closes today 16:00 (Asia/Jakarta); assignment "Reflection 2" due tomorrow; live
  session Thursday 19:00.
- 7-day activity chart: lesson completions `[2,0,3,1,0,4,2]`, unit "lessons", time zone explicit.
- My courses table: course, offering, status, enrolled date, progress, grade only when published.
- Empty state when no enrollment: authorized discovery + invite help, no fake score.

## My learning / discovery (LE-02)

Enrolled: Algebra (in progress), Leadership (completed), Science practicals (not started).
Eligible discovery: "Data literacy basics" (public, free), "Facilitation clinic" (private, invitation
required), "Advanced algebra" (prerequisite: Algebra completion; locked until met).

## Offering detail (LE-03)

Title, instructor, mode, schedule, duration, capacity, access duration, price/visibility distinction,
refund policy. Enrollment states: not enrolled, free enrollment confirmed, private invitation required,
full/waitlist, denied. Enrollment confirmation is server-authoritative.

## Player (LE-04)

Blocks: video with captions/transcript, PDF, audio, text article, embed. Outline with sections and
completion state. Locked lesson shows prerequisite and authorized path. Offline shows last synced
progress; completion pending until server confirms. No answer key in practice content.

## Schedule (LE-05)

Agenda: live session (upcoming), assessment window (open), live session (ended), class (canceled).
Times localized with timezone; join eligibility stated.

## Assessment attempt (LE-06)

Instructions: 5 questions, 30 minutes server-authoritative, one attempt, allowed resources, AI disabled.
States: not started, in progress (autosave timestamp), reconnecting (timer continues), expired,
submitting, submitted. Refresh cannot reset the timer. Submit review lists answered/unanswered/flagged.

## Assessment result (LE-07)

Released result: score 80/100, per-question feedback, attempt history. Withheld result: score hidden,
release policy stated. Pending: submission received, grading not complete.

## Assignment (LE-08)

Prompt, rubric, deadline, file rules. States: draft, submitted, returned with feedback, resubmitted,
late. Upload is disabled with reason (no provider) or simulated metadata only.

## Progress (LE-09)

Completion by course, published grades only, certificate eligibility. Empty state when no activity.
Withheld grades are not shown as zero.

## Certificates (LE-10)

Issued: Algebra foundations certificate, issued date, verification token. Pending: Leadership
(completion rule not met). Revoked: example with reason. Download disabled with reason when no PDF
provider.

## Notifications (LE-11)

Unread: assessment closing, live reminder, grade released. Preferences: email/in-app per category,
quiet hours. Empty state when none.

## Public verification (LE-12)

Valid token: holder name, course, issue date, status, issuer. Expired/revoked/not-found: distinct
messages, minimum data only, no account details.

## AI shell

Context label (course/lesson), quota, sources list, stop/retry, feedback. Exam/live/restricted contexts
show the restriction reason; no auto-send. Full AI flows belong to FE07.

## Scope / integrity tests

- Learner cannot see another learner's attempts/grades.
- Private offering requires invitation; free enrollment is confirmed server-side only.
- Withheld result never reveals score.
- Offline completion stays pending.
- Public verification for unknown token returns not-found, not another learner's data.

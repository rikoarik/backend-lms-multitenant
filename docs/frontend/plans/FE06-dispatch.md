# FE06 dispatch — advanced examination / CBT (EX-01..EX-02)

Dependencies: FE04 (authoring), FE05 (learner attempt).

## Scope
Two families, web mock only. Server-authoritative timer/eligibility and proctoring remain Go/provider
responsibilities; no biometric or live-invigilation claim.

## Families
| ID | Route | Deliver |
|---|---|---|
| EX-01 | `/t/[slug]/exams/sessions` | session table, create form, exam window/timezone, pool, eligibility, capacity, accommodations summary; scheduled/live/closed/canceled; overlap validation; no timer reset claim |
| EX-02 | `/t/[slug]/exams/incidents` | incident monitor, detail, accommodation grant/expiry, decision + reason; open/reviewed/dismissed; connection-loss labelled non-biometric |

## Data / behavior
- Session: id, title, course, window start/end, timezone, pool, questions, capacity, registered,
  eligibility (membership/branch/prerequisite), state, accommodations count.
- Create validates title, window order, no overlapping window for the same cohort, positive capacity,
  pool question count >= requested, and explicit timezone.
- Eligibility deny is typed and explained; no seat is reserved.
- Incident: learner, assessment, signal (connection loss / focus change), at, state, accommodation,
  decision reason. Decision requires reason >=8 chars; expired accommodation cannot be granted.
- No webcam/microphone capture, no identity check, no learner behaviour is fabricated.

## Tests / evidence
- Vitest: overlap validation, eligibility denial, accommodation reason required, incident decision reason,
  no biometric data in payload.
- Playwright EX-01 at 1440/1024/390; EX-02 desktop; one h1, no overflow; screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, demo adapter only, no provider call, no G-gate claim.

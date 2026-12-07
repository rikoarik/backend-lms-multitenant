# FE05 dispatch — Learner experience & contextual AI panel shell (LE-01..LE-12)

Dependency: FE04 (complete enough for shared contracts; review pending).

## Scope
Implement 12 learner families using the existing typed ports and synthetic fixtures. Web only; no provider,
payment, live media, identity or AI call is real. The AI panel is a shell — no send/answer is simulated.

## Roles / identities
- Learner: `u_dimas` (Nusantara + Aurora), `u_rani` learner mode where applicable.
- Guardian: `u_nadia` must be denied learner-only AI/assessment content.
- Instructor preview: `u_sari` may preview a course read-only; no answer key in practice content.
- Branch scope and tenant isolation from FE04 apply.

## Families
| ID | Route | Notes |
|---|---|---|
| LE-01 | `/t/[slug]/learn` | resume max 2, tasks, 7-day chart, my courses; empty state |
| LE-02 | `/t/[slug]/learn/courses` | enrolled + eligible discovery, locked prerequisite, invitation-only |
| LE-03 | `/t/[slug]/learn/courses/[courseId]` | offering detail, price/visibility distinction, enroll states |
| LE-04 | `/t/[slug]/learn/courses/[courseId]/lessons/[lessonId]` | player blocks, outline, offline/last-synced, no answer key |
| LE-05 | `/t/[slug]/learn/schedule` | agenda, localized times, join eligibility |
| LE-06 | `/t/[slug]/learn/assessments/[assessmentId]` | attempt states, server-authoritative timer copy, reconnect, submit review |
| LE-07 | `/t/[slug]/learn/assessments/[assessmentId]/result` | released/withheld/pending; history |
| LE-08 | `/t/[slug]/learn/assignments/[assignmentId]` | draft/submitted/returned/resubmitted/late; upload disabled |
| LE-09 | `/t/[slug]/learn/progress` | completion, published grades only, certificate eligibility |
| LE-10 | `/t/[slug]/learn/certificates` | issued/pending/revoked; download disabled |
| LE-11 | `/t/[slug]/learn/notifications` | unread, preferences, quiet hours, empty |
| LE-12 | `/verify/[token]` | valid/expired/revoked/not-found; minimum data |

## AI shell
Context label, quota, sources, stop/retry, feedback. Exam/live/restricted contexts show the reason and
disable send. No auto-send, no fake answer.

## Required tests / evidence
- Vitest: learner access gates, tenant/branch isolation, assessment timer does not reset, withheld grade
  is not shown as zero, revoked certificate, public verification minimal disclosure.
- Playwright: LE-01, LE-04 player/offline, LE-06 attempt submit review, LE-07 withheld, LE-12 public token;
  all six widths; one h1, no page overflow; screenshots.
- Full verify, full e2e, live/demo builds, marker check; independent review.

## Guardrails
- Token-only styling; thin routes; no fixture imports outside demo/tests; no provider/AI/payment call.
- Do not touch FE03/FE04 files while FE04 review runs; extend shared types/ports only where required.

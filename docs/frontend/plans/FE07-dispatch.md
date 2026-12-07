# FE07 dispatch — AI learning (AI-01..AI-04)

Dependencies: FE04 (authoring), FE05 (learner shell), FE06 (exam restrictions).

## Scope
Four families. No AI provider is called anywhere: every job/answer is synthetic, labelled, and never
auto-applied. Exam, age and consent restrictions must show a reason and disable send/apply.

## Families
| ID | Route | Deliver |
|---|---|---|
| AI-01 | `/t/[slug]/ai/tutor` | contextual thread, sources, quota, stop/retry, feedback; streaming/draft/stopped/failed/quota/blocked |
| AI-02 | `/t/[slug]/ai/authoring` | job → outline/lesson/question/rubric draft, side-by-side preview, insert/edit, queued/running/complete/failed/quota |
| AI-03 | `/t/[slug]/ai/review` | suggestion queue, accept/edit/reject + reason; pending/accepted/rejected |
| AI-04 | `/t/[slug]/ai/settings` | provider allowlist, quota, retention, consent; configured/disabled/over-quota |

## Behavior rules
- No auto-send: the learner must submit a prompt; nothing is generated on page load.
- Restricted contexts (exam in progress, live session, minor without consent) return `blocked` with a
  reason and a disabled composer.
- Authoring output is a **draft**. Insert requires an explicit human action; nothing is published,
  graded or enrolled.
- Suggestion accept/reject requires a reason for reject; a suggestion never changes a grade by itself.
- Quota exhaustion returns a typed `quota` error with reset guidance; no usage is invented.
- Settings never return a secret; only `configured/disabled` and a masked placeholder. Provider
  verification is disabled with a reason (no credential).
- Every AI surface shows the synthetic-data label and the model/provider is named as not connected.

## Tests / evidence
- Vitest: exam restriction blocks send, draft is not published, suggestion reject requires reason,
  quota error is typed, settings never expose a secret, no provider call exists in the adapter.
- Playwright AI-01 at 1440/1024/390 and AI-03 desktop; one h1, no overflow, screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, demo adapter only, no network to any AI endpoint.

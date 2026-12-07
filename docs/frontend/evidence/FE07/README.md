# FE07 evidence — AI learning (AI-01..AI-04)

Status: **PARTIAL** — implementation and focused tests pass; exam restriction is now server-derived, the per-learner thread and quota are fixed; the live-room restriction remains named. Web mock only.
No AI provider is contacted, no token is billed and no answer is generated. Date: 2026-12-04.

## Families (4/4 implemented)

| ID | Route | Delivered |
|---|---|---|
| AI-01 | `/t/[slug]/learn/ai` | contextual thread, sources, quota, consent/exam/live restriction, no auto-send |
| AI-02 | `/t/[slug]/ai/authoring` | job → outline/lesson/question/rubric draft, read-only preview, explicit insert, never publishes |
| AI-03 | `/t/[slug]/ai/review` | suggestion queue, accept/reject with reason, never changes a grade |
| AI-04 | `/t/[slug]/ai/settings` | provider allowlist (masked), quota, retention, consent, verification disabled with reason |

## Boundaries enforced in the mock data layer

- AI-01 admits learner plus owner/admin/branch_admin/instructor; a guardian gets a typed `denied`.
- AI state is keyed per tenant (`Record<tenantId, AIState>`), so a draft, prompt or decision from one
  workspace is never served in another.
- The tutor is consent-gated: `restriction: "consent"` and a disabled composer until consent is recorded,
  with a `Grant AI consent` action on the restricted screen.
- Exam and live contexts return `restriction: "exam"` / `"live"` derived from the exam/live fixtures, never
  from a client flag.
- Quota counters are real: sends and jobs consume `tutorUsed` / `authoringUsed` and a typed `blocked` result
  is returned at the limit.
- Sending a message records a synthetic reply that states no model is connected; nothing is generated.
- Authoring output is a draft. Insertion is an explicit human action and never publishes or grades.
- Rejecting a suggestion requires a reason ≥ 8 characters; accepting never changes a grade.
- Settings never return a credential — only `configured/missing` plus a masked placeholder; provider
  verification is disabled with a reason (no credential, no outbound connection).
- Retention must be 1–365 days; consent can be granted or withdrawn by an owner/admin or the learner.
- No network request to any AI endpoint exists in the adapter.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **85 Vitest / 9 files** |
| `npm test -- features/ai/ai.test.tsx` | pass — **7/7** |
| `npx playwright test e2e/ai.spec.ts` | pass — **24/24** across 1440/1280/1024/768/390/360 |
| `npm run test:e2e` | pass — **290 passed / 10 intentional skips** across six widths |
| `npm run build` | pass — no mock/demo modules |
| `npm run build:demo` | pass — 26 mock markers |

FE07 unit coverage (10 cases): guardian denial, consent gate, no model call, tenant-isolated AI state,
exam/live restriction, authoring quota, draft not published, suggestion reject reason, no credential in
settings, learner denied settings.

Artifact: `docs/frontend/evidence/FE00/build/artifact.sha256` (`be5c531b…`).

## Screenshots

`docs/frontend/evidence/FE07/screenshots/` — `ai-01-tutor`, `ai-02-authoring`, `ai-04-settings`,
per responsive project.

## Known limitations

- All AI output is synthetic. No model, embedding, moderation or transcription provider is connected.
- Provider verification, retention deletion and consent propagation are NOT_RUN.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
# FE11 evidence — corporate & community (CP-01..CP-04, CM-01..CM-04)

Status: **REVIEW → fixes applied** — independent review returned FIX_REQUIRED (6 blockers); all six are
addressed below and the package is re-verified. Web mock only. No mail, push, AI moderation or social
provider is connected. Date: 2026-12-04.

## Families (8/8 implemented)

| ID | Route | Delivered |
|---|---|---|
| CP-01 | `/t/[slug]/corporate/groups` | employee groups, manager, headcount, onboarding/SOP path |
| CP-02 | `/t/[slug]/corporate/assignments` | training assignments, audience, due date, completion state, rules |
| CP-03 | `/t/[slug]/corporate/competencies` | competency/compliance matrix, counts, override with reason (annotates, never erases) |
| CP-04 | `/t/[slug]/corporate/team` | supervisor-scoped team dashboard, overdue counts |
| CM-01 | `/t/[slug]/community` | feed, space visibility, report a post with a category |
| CM-02 | `/t/[slug]/community/groups` | groups with public/private/invite visibility, membership |
| CM-03 | `/t/[slug]/community/achievements` | points, badges, opt-in leaderboard (no ranking returned without an opt-in) |
| CM-04 | `/t/[slug]/community/moderation` | report queue (including newly reported posts), decision with reason, appeal note |

## Review blockers and their resolution

| Blocker | Resolution |
|---|---|
| H1 override replaced the original state and counts | `buildCorporateCompetencies` keeps `state`/counts and only annotates the row (`… · override`); the unit test asserts the row stays `overdue` and `counts` are unchanged. |
| H2 "requires a reason" e2e matched the static field hint | Both tests now assert the dynamic rejection (`/Record an override reason/i`, `/Record a moderation reason/i`). Field hints were reworded so they cannot collide. |
| H3 the 4/4 claim was not reproducible | Re-run and re-recorded below; screenshots regenerated for every viewport. |
| H4 families were unreachable and the preset was not enforced | The corporate and community presets now have their own demo identities (Tika Suryani @ Rimba Labs, Bima Prakoso @ Kolektif Kreator); `assertCommunityPreset` denies CP-* outside `corporate` and CM-* outside `community`/`creator`, proven by unit and e2e. |
| H5 leaderboard was opt-in in copy only and `isSelf` was hardcoded | No ranking is returned for anyone while no opt-in control exists; the note says so. Any future entry derives `isSelf` from `ctx.actor`, never a literal. |
| M3 "audited" claimed a store that does not exist | Copy now says the override is stored with the row in the demo session and that no audit log is written. |
| M1 reporting a post never reached the queue | Reported posts are merged into the moderation queue as open items (deduped against seeded cases) and can be decided; asserted in unit tests. |

## Boundaries enforced in the mock data layer

- Corporate surfaces require the `corporate` preset and an owner/admin/branch_admin/supervisor grant;
  community surfaces require `community`/`creator` and a membership, moderator or administrator grant.
- A compliance override requires a reason ≥ 8 characters, is labelled on the row, and changes no count.
- The supervisor dashboard is scoped to the team only.
- Reporting a post requires a category, never hides the post, and creates a moderation case.
- A moderation decision requires a reason; nothing is deleted and no AI moderation is called.
- Group visibility is not access: a private/invite group needs explicit membership.
- No mail, push, notification or social provider is called anywhere.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **152 Vitest / 15 files** |
| `npm test -- features/corporate/corporate.test.tsx` | pass — **7/7** |
| `npx playwright test e2e/corporate.spec.ts --project=desktop` | pass — **5/5** |
| full suite per project | desktop 81 passed / 1 skip; wide 79 / 3; tablet 79 / 3; tabletPortrait 79 / 3; small 79 / 3; mobile — see `docs/frontend/evidence/FE00/build/e2e-*.log` |
| builds | live and demo builds recorded in `docs/frontend/evidence/FE00/build/` |

Unit coverage (7 cases): corporate admin allowed / learner and other preset denied, override reason +
unchanged counts + annotation, supervisor scoping, no ranking without opt-in, report category + queue
linkage + no auto-hide, moderation reason + decision, learner denied the decision.

## Screenshots

`docs/frontend/evidence/FE11/screenshots/` — `cp-01-groups`, `cp-03-competencies`, `cm-01-feed`,
`cm-04-moderation`, per responsive project.

## Known limitations

- Corporate/community data is synthetic. Mail, push, AI moderation and social delivery are NOT_RUN.
- Leaderboard opt-in has no control in this build, so no ranking is ever returned (safe direction).
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- Mutation confirmations are held above the reload gate on CP-03, CM-01 and CM-04 so a refetch does not
  discard them.

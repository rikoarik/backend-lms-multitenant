# FE11 dispatch — corporate & community (CP-01..CP-04, CM-01..CM-04)

Dependencies: FE06 (exams), FE08 (live).

## Scope
Eight families for the corporate and community presets: teams/departments and compliance on one side,
public communities, cohorts and moderation on the other. Same codebase, preset-driven terminology.

## Families
| ID | Route | Deliver |
|---|---|---|
| CP-01 | `/t/[slug]/corporate/teams` | teams/departments, manager, headcount, learning assignment |
| CP-02 | `/t/[slug]/corporate/compliance` | compliance matrix, required vs completed, due dates, evidence |
| CP-03 | `/t/[slug]/corporate/onboarding` | new-hire journey, milestones, owner, blocked step |
| CP-04 | `/t/[slug]/corporate/certifications` | certification register, expiry, renewal window, reminder policy |
| CM-01 | `/t/[slug]/community/spaces` | spaces/groups, visibility public/private/invite, member count |
| CM-02 | `/t/[slug]/community/feed` | post list, author, reactions, report action with reason |
| CM-03 | `/t/[slug]/community/moderation` | report queue, decision, reason, appeal note; open/upheld/dismissed |
| CM-04 | `/t/[slug]/community/members` | member directory, roles, invite/remove with reason |

## Behavior rules
- Compliance completion requires evidence; a manual override needs a reason and is audited.
- Certification expiry is computed from a fixed demo clock; an expired certification is never shown as valid.
- Community visibility is not access: a private space requires an explicit membership.
- Reporting a post requires a category; moderation decisions require a reason ≥8 characters.
- Removal/invite requires a reason; nothing is deleted silently — the record keeps a state.
- No content moderation AI is called; the queue is human-decided.
- No email/push is sent for invitations or reminders.

## Tests / evidence
- Vitest: compliance override reason, expired certification, private-space access denial, report
  category required, moderation reason required, member removal reason, no AI moderation call.
- Playwright CP-02, CM-02, CM-03 at 1440/1024/390; one h1, no overflow, screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, preset terminology, no provider or AI call.

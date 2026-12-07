# FE01 evidence — authentication, global account, onboarding

Status: **FE_VERIFIED_MOCK** — independent review returned FIX_REQUIRED (5 High/6 Medium); both fix passes were re-checked and passed. Web mock only.

## Families implemented (7/7)

| ID | Route | Implemented states / interactions |
|---|---|---|
| AU-01 | `/auth/sign-in` | sign-in, MFA challenge, reset request, reset-recorded, inline errors, demo account fill, password visibility, success redirect |
| AU-02 | `/account/profile` | profile, locale/time zone/notification preferences, session list + revoke confirmation, export request, deletion acknowledgement with confirmation text |
| AU-03 | `/account/workspaces` | memberships (two tenants), lifecycle/plan/roles/branches, switch + redirect, invitations accept/decline/expired, recent access |
| ON-01 | `/` | marketing hero, six template presets, three example plans, FAQ, explicit pricing-pending note, synthetic workspace preview |
| ON-02 | `/onboarding/setup` | four-step wizard, ownership, template selection, slug check, review, simulated provisioning queue |
| ON-03 | `/onboarding/assisted` | case header, provisioning step states, CSV preview + validation issues, activity timeline, disabled provider actions with reasons |
| ON-04 | `/onboarding/checklist` | completion progress, sections, optimistic mock toggle, blocker, next action |

## Requirement coverage (UI-level)

- FR-02/03/04/05/06/28/30 surfaces are represented; no claim of backend enforcement.
- Two distinct tenants (Nusantara school, Aurora training center) plus six presets from source.
- Tenant/branch/role context reset on switch; invitations are membership-scoped.
- No final pricing: every price is labelled example/pending.
- No real identity, email, payment, export, deletion or provisioning; actions return simulated results.

## Verification

| Command | Result |
|---|---|
| `npm run verify` | pass (typecheck, lint, 34 unit/contract tests, guards) |
| `npm run test:e2e` | 152 passed / 10 expected skips across 1440/1280/1024/768/390/360; includes sign-in + MFA, reset-confirm errors, deletion error, invitation acceptance, workspaces, profile, setup, assisted, checklist, tenant routes |
| `npm run build` / `build:demo` | pass; live check OK with no markers; demo check OK (26 markers); artifact hash recorded |

Screenshots (desktop + mobile): marketing, sign-in, MFA, workspaces, profile, setup review, assisted, checklist.

## Known limitations / pending integration

- Password reset confirmation and MFA are simulated; no token or identity provider. Interface copy is not localised (preference is labelled honestly); this is a known limitation.
- Invitations, export, deletion, provisioning and checklist mutations are in-memory demo state.
- Profile export/deletion results require Go authorization, signed jobs and audit — NOT_RUN.
- Independent review returned FIX_REQUIRED twice; the second re-check passed with no High/Medium blocker. Fixes: CTA contrast, neutral account breadcrumb, reset-confirm with token/weak/mismatch errors, in-dialog destructive errors, responsive invitations, ARIA-described fields, date formatting, slug availability gate, invitation acceptance→membership, support-access rendering, provisioning status preview, distinct mutation errors, pending timeout. Closed in the second re-check.

# Frontend backlog — expanded acceptance slices

Source: FRONTEND-PLAN.md, DESIGN.md, app-flow.md, PRD FR/BR. A family is not one screen; each row
lists the variants this mission must present. IDs remain the source of truth.

## FE02 — Tenant workspace, organization, settings (11 families)

| ID | Variants / interactions | States that must be real | Roles / scope | FR |
|---|---|---|---|---|
| TN-01 | overview KPIs, queues, 7-day chart, setup checklist | loading, empty, error, past-due banner, restricted | owner/admin/branch admin | 04,13 |
| TN-02 | branches list, create/edit, department/group map | empty branch, inactive branch, validation | owner/admin/branch admin | 04 |
| TN-03 | members table, search/filter, invite dialog, CSV preview, suspend | no-results vs no-data, invited/suspended, denied | scoped admin | 03,04 |
| TN-04 | role cards, permission/scope matrix, high-risk confirm | read-only, re-auth required, denied | owner/admin | 04,28 |
| TN-05 | accent + contrast validation, terminology, locale/domain, preview | invalid accent, unsaved guard, saved | owner/admin | 05 |
| TN-06 | module catalog, dependencies, activation impact | enabled, locked, dependency-blocked, plan-limited | owner/admin | 05,29 |
| TN-07 | plan/trial, invoices, change preview, past due | trial, active, past due, pending invoice | owner/finance | 06 |
| TN-08 | seats/storage/AI/live quotas, add-ons, reset dates | near quota, over quota, add-on pending | owner/admin | 05,06,25 |
| TN-09 | consent, guardian policy, retention, export requests | pending/ready/expired, policy-required disabled | authorized admin | 28 |
| TN-10 | audit timeline, scoped support access, owner transfer | active/expired support access, re-auth | owner/admin | 03,28 |
| TN-11 | request stepper, branding/domain config, build queue | draft, submitted, in review, blocked | owner | 27 |

Closure requires: types + ports + mock cases, thin routes, role/branch differences, loading/empty/error
via scenario harness, responsive screenshots, token/architecture/route guards, unit/component tests and
focused Playwright. Provider/billing/security actions stay disabled with reasons or return explicit
simulated status; never fake success.

## FE03 — Platform superadmin (9 families)

PL-01 overview/alerts; PL-02 tenants list/detail/lifecycle/support access; PL-03 plans/entitlements;
PL-04 module catalog/dependencies; PL-05 billing reconciliation; PL-06 usage/health; PL-07 support/audit;
PL-08 white-label queue; PL-09 config/security/providers. Must keep platform neutral branding, forbid
tenant-private content by default, require reason/scope/expiry for support access, and show consequences
before suspend/resume.

## FE04 — Learning management (14 families)

LR-01 course list/detail; LR-02 3-pane builder/lesson editor/preview (autosave draft only); LR-03 versions/
publish validation/migration; LR-04 offerings/cohorts/schedule/capacity; LR-05 enrollments/waitlist/revoke;
LR-06 question bank/import; LR-07 assessment editor/rules/preview; LR-08 assignment/rubric/deadline;
LR-09 evaluation queue/detail; LR-10 gradebook/publish/revise/incident; LR-11 calendar/announcements;
LR-12 media upload/processing; LR-13 certificate template/issue/revoke; LR-14 instructor overview.

## FE05–FE12 seeds

- FE05 learner home/player/assessment/assignment/progress/certificates/notifications/verify; contextual AI
  shell (no auto-send, exam restriction).
- FE06 CBT scheduling/pool + incident/accommodation review; server-authoritative timer copy.
- FE07 tutor thread/sources; AI authoring draft; review suggestions; tenant AI quota/allowlist.
- FE08 live schedule/lobby/room/review/replay; consent, reconnect, recording status.
- FE09 storefront/checkout/pending/receipt/order management/listings/reconciliation/reports.
- FE10 school academic/roster/attendance/report cards/guardians/tuition; university semesters/SKS/grades.
- FE11 corporate groups/assignments/competencies/team; community feed/groups/achievements/moderation.
- FE12 analytics/exports; integrations/webhooks/logs; automation templates/runs.

Each FE closure follows the same evidence contract: matrix, mock mode, screenshots, commands/results,
review findings, limitations, and no G0–G5 advancement.

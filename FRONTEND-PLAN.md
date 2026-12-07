# FRONTEND-PLAN.md — frontend-first execution

Status: FE mission scope; not G0/G1/G2 approval. Original PRD/DESIGN/app-flow/testing/implementation plan remain authoritative. FE packages are a web-only projection of WP00–WP16, not replacement delivery gates. All screen families below include web/responsive variants; native Flutter is outside this mission.

## Dependency DAG and package closure

| Package | Scope | Depends on | Screen families |
|---|---|---|---:|
| FE00 | Foundation, design system, app shell & system states | Baseline audit | 2 |
| FE01 | Authentication, global account & onboarding | FE00 | 7 |
| FE02 | Tenant workspace, organization & tenant settings | FE01 | 11 |
| FE03 | Platform superadmin | FE01 | 9 |
| FE04 | Learning management & instructor tools | FE02 | 14 |
| FE05 | Learner experience & contextual AI panel shell | FE04 | 12 |
| FE06 | Advanced examination / CBT | FE04, FE05 | 2 |
| FE07 | AI learning | FE04, FE05, FE06 | 4 |
| FE08 | Live learning | FE04, FE05 | 5 |
| FE09 | Course commerce | FE02, FE04, FE05 | 6 |
| FE10 | School & higher education | FE06, FE08, FE09 | 10 |
| FE11 | Corporate & community | FE06, FE08 | 8 |
| FE12 | Reporting, integrations & automation | FE03, FE07, FE09, FE10, FE11 | 6 |
| FE13 | Cross-module frontend closure | FE00–FE12 | 0 |

Total: 96 unique screen families. FE13 adds regression, not new screen IDs. FE00 and FE01 run first; then only dependency-ready packages may run. FE02 and FE03 can run in parallel after FE01 if file ownership is disjoint. FE04 authoring and LE shell share contracts; FE05 implements learner navigation and context shell, FE07 owns full AI flows. Do not count placeholder shell as feature closure. Do not implement mock Go services, Flutter, provider connections, or production deployment.

## Per-feature backlog (initial PENDING; split families into route variants and interactions before execution)

Use the exact source role, FR and route. A family is not a single screen: implement all relevant list/detail/create/edit, dialog and state variants specified by DESIGN and app-flow. Use original FR-xx, BR, J/F and test IDs; discover applicable BR and tests from source before implementation. Every row is a task seed, not an approved API or claim of completion.

### FE00 — Foundation, design system, app shell & system states

Dependencies: audit and authorized FE mock scope.

Additional tasks: inspect workspace; establish shared token manifest and generation; token/architecture lint; typed data ports and fixture isolation; shell layouts, sidebar, breadcrumbs, tenant and role context; component gallery; web test harness; reference review; record candidate decisions.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| SY-01 | No access/module disabled/quota/restricted/suspended | `/status/access` | Contextual | 03,05,06,28 |
| SY-02 | Offline/error/reconnect/not found/update required | `/status/recovery` | Contextual | 26,28 |

### FE01 — Authentication, global account & onboarding

Dependencies: FE00.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| AU-01 | Sign-in, verify, reset, MFA/recovery | `/auth/sign-in` | Global user | 03,28 |
| AU-02 | Account profile/preferences, sessions, export/delete | `/account/profile` | Global user | 03,28 |
| AU-03 | Tenant switcher, invitations, join and membership status | `/account/workspaces` | Global user | 02,03,26 |
| ON-01 | SaaS marketing, plan overview and signup | `/` | Prospective owner | 02,06 |
| ON-02 | Setup wizard template/slug/branch/owner/trial | `/onboarding/setup` | Tenant owner | 02,04,05,06 |
| ON-03 | Assisted onboarding and CSV preview/provisioning status | `/onboarding/assisted` | Platform support/owner | 02,03,30 |
| ON-04 | Tenant activation checklist | `/onboarding/checklist` | Tenant owner/admin | 02,07,08 |

### FE02 — Tenant workspace, organization & tenant settings

Dependencies: FE01.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| TN-01 | Tenant overview, branch scope and queues | `/t/:slug/overview` | Owner/admin | 04,13 |
| TN-02 | Branches, departments, groups | `/t/:slug/organization/branches` | Owner/admin/branch admin | 04 |
| TN-03 | Members list/detail/invite/import/suspend | `/t/:slug/organization/members` | Scoped admin | 03,04 |
| TN-04 | Roles & permissions, grant/scope preview | `/t/:slug/organization/roles` | Authorized admin | 04,28 |
| TN-05 | Branding/terminology/locale/domain | `/t/:slug/settings/branding` | Owner/admin | 05 |
| TN-06 | Module catalog/detail/activation/dependency check | `/t/:slug/modules` | Owner/admin | 05,29 |
| TN-07 | Subscription, invoice, trial/renew/upgrade/downgrade | `/t/:slug/billing` | Owner/finance granted | 06 |
| TN-08 | Usage limits, add-ons, AI/storage/live | `/t/:slug/billing/usage` | Owner/admin granted | 05,06,25 |
| TN-09 | Privacy, consent, guardian policy, export requests | `/t/:slug/settings/privacy` | Authorized admin | 28 |
| TN-10 | Tenant audit, support, owner transfer | `/t/:slug/settings/audit` | Owner/admin granted | 03,28 |
| TN-11 | White-label request/config/preview/status | `/t/:slug/settings/white-label` | Owner | 27 |

### FE03 — Platform superadmin

Dependencies: FE01.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| PL-01 | Platform overview, operational alerts | `/platform/overview` | Platform admin | 01,06,25 |
| PL-02 | Tenants list/detail, lifecycle and support access | `/platform/tenants` | Platform admin/support | 01,02,28 |
| PL-03 | Plan/version & entitlement editor | `/platform/plans` | Platform admin | 01,05,06 |
| PL-04 | First-party module catalog & dependencies | `/platform/modules` | Platform admin | 01,05,29 |
| PL-05 | Subscription/invoice/payment reconciliation | `/platform/billing` | Platform admin | 06 |
| PL-06 | Usage, AI/media cost & system health | `/platform/usage` | Platform admin | 01,15,16,25 |
| PL-07 | Support cases, restricted access request, audit | `/platform/support` | Platform admin/support | 01,28 |
| PL-08 | White-label provisioning/build/release queue | `/platform/white-label` | Platform admin | 27 |
| PL-09 | Platform config, security & provider settings | `/platform/settings` | Platform admin | 01,25,28,30 |

### FE04 — Learning management & instructor tools

Dependencies: FE02.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| LR-01 | Course catalog/manage list & course detail | `/t/:slug/learning/courses` | Admin/instructor | 07 |
| LR-02 | Course outline/builder/lesson editor/preview | `/t/:slug/learning/courses/:courseId/builder` | Admin/instructor | 07,15,23 |
| LR-03 | Version history, publish validation, migration | `/t/:slug/learning/courses/:courseId/versions` | Admin/instructor granted | 07,08 |
| LR-04 | Offerings/cohorts/schedule/capacity & roster | `/t/:slug/learning/offerings` | Admin/instructor | 08,12,26 |
| LR-05 | Enrollment/invite/waitlist/withdrawal/revoke | `/t/:slug/learning/offerings/:offeringId/enrollments` | Admin/instructor granted | 08 |
| LR-06 | Question bank/import/pool | `/t/:slug/learning/question-bank` | Instructor | 10,22,23 |
| LR-07 | Assessment editor/rules/preview | `/t/:slug/learning/assessments` | Instructor | 10,22 |
| LR-08 | Assignment editor/rubric/deadline | `/t/:slug/learning/assignments` | Instructor | 11 |
| LR-09 | Evaluation queue, attempt/submission detail | `/t/:slug/learning/evaluation` | Instructor/evaluator | 10,11,26 |
| LR-10 | Gradebook, publish/revise grades, incident review | `/t/:slug/learning/grades` | Instructor/evaluator granted | 10,11,22 |
| LR-11 | Calendar & announcements editor | `/t/:slug/learning/calendar` | Admin/instructor | 12 |
| LR-12 | Media library/upload/processing/detail | `/t/:slug/learning/media` | Admin/instructor | 15 |
| LR-13 | Certificate template/eligibility/issue/revoke | `/t/:slug/learning/certificates` | Authorized admin | 14 |
| LR-14 | Instructor overview and assigned tasks | `/t/:slug/teach` | Instructor | 07,10,11,16,26 |

### FE05 — Learner experience & contextual AI panel shell

Dependencies: FE04.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| LE-01 | Learner home / resume / tasks | `/t/:slug/learn` | Learner | 09,12,13,24,26 |
| LE-02 | My learning list & eligible discovery | `/t/:slug/learn/courses` | Learner | 08,09,26 |
| LE-03 | Course/offering detail, free/private enrollment | `/t/:slug/learn/offerings/:offeringId` | Learner | 08,09,26 |
| LE-04 | Player (text/video/PDF/audio/embed), outline | `/t/:slug/learn/offerings/:offeringId/lessons/:lessonId` | Learner | 09,15,26 |
| LE-05 | Schedule/agenda/session detail | `/t/:slug/learn/schedule` | Learner | 12,16,26 |
| LE-06 | Assessment instruction & attempt | `/t/:slug/learn/assessments/:assessmentId/attempt` | Learner | 10,22,26 |
| LE-07 | Assessment result/attempt history | `/t/:slug/learn/assessments/:assessmentId/results` | Learner | 10,22,26 |
| LE-08 | Assignment detail/submission/resubmit/feedback | `/t/:slug/learn/assignments/:assignmentId` | Learner | 11,26 |
| LE-09 | Progress/grades/completion history | `/t/:slug/learn/progress` | Learner | 09,13,26 |
| LE-10 | Certificates list/detail/download | `/t/:slug/learn/certificates` | Learner | 14,26 |
| LE-11 | Notifications & preferences | `/t/:slug/learn/notifications` | Member | 12,26 |
| LE-12 | Public certificate verification | `/verify/:token` | Verifier | 14,28 |

### FE06 — Advanced examination / CBT

Dependencies: FE04, FE05.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| EX-01 | CBT session scheduling/pool/eligibility | `/t/:slug/exams/sessions` | Admin/instructor | 22 |
| EX-02 | Exam incident monitor/review/accommodations | `/t/:slug/exams/incidents` | Authorized evaluator | 22 |

### FE07 — AI learning

Dependencies: FE04, FE05, FE06.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| AI-01 | Contextual tutor/thread/source/feedback | `/t/:slug/learn/ai` | Learner | 24,26 |
| AI-02 | AI authoring job, draft preview/editor | `/t/:slug/ai/authoring` | Instructor | 23,25 |
| AI-03 | AI recommendations and grading assistance review | `/t/:slug/ai/review` | Instructor/admin | 25 |
| AI-04 | Tenant AI configuration, quota/allowlist/usage | `/t/:slug/ai/settings` | Owner/admin | 25,28 |

### FE08 — Live learning

Dependencies: FE04, FE05.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| LV-01 | Live schedule/create/manage/attendance policy | `/t/:slug/live/sessions` | Admin/instructor | 16 |
| LV-02 | Lobby/device/permission/consent | `/t/:slug/live/sessions/:sessionId/lobby` | Eligible member | 16,26,28 |
| LV-03 | Live room host/participant/moderator modes | `/t/:slug/live/sessions/:sessionId/room` | Host/learner/moderator | 16,26 |
| LV-04 | Attendance correction, recording/replay processing | `/t/:slug/live/sessions/:sessionId/review` | Host/admin | 15,16 |
| LV-05 | Authorized replay player | `/t/:slug/live/sessions/:sessionId/replay` | Learner | 09,16,26 |

### FE09 — Course commerce

Dependencies: FE02, FE04, FE05.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| CO-01 | Tenant storefront catalog & course detail | `/s/:slug` | Visitor/learner | 17,26 |
| CO-02 | Cart/checkout/quote/reservation | `/t/:slug/commerce/checkout` | Learner | 17 |
| CO-03 | Payment pending/result/receipt/order history | `/t/:slug/commerce/my-orders` | Learner | 17,26 |
| CO-04 | Listing/price/discount/storefront manager | `/t/:slug/commerce/listings` | Admin/commerce | 17 |
| CO-05 | Orders, refunds, disputes & reconciliation | `/t/:slug/commerce/orders` | Finance granted | 17 |
| CO-06 | Sales metrics/exports | `/t/:slug/commerce/reports` | Finance/admin granted | 13,17 |

### FE10 — School & higher education

Dependencies: FE06, FE08, FE09.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| SC-01 | Academic year/term/class/subject configuration | `/t/:slug/school/academic` | School admin | 18 |
| SC-02 | Student/teacher roster and class placement | `/t/:slug/school/roster` | School admin | 18 |
| SC-03 | Attendance log/correction & class report | `/t/:slug/school/attendance` | Admin/teacher | 18 |
| SC-04 | Report card review/publish/period closure | `/t/:slug/school/report-cards` | Admin/teacher | 18 |
| SC-05 | Guardian link/verification/consent review | `/t/:slug/school/guardians` | Admin/guardian | 18,28 |
| SC-06 | Tuition invoice/payment record/receipt/aging | `/t/:slug/school/tuition` | Finance | 18 |
| SC-07 | Guardian portal (linked child/attendance/results/tuition) | `/t/:slug/guardian` | Guardian | 18,28 |
| HE-01 | Study program/semester/academic config | `/t/:slug/university/academic` | Academic admin | 19 |
| HE-02 | SKS/offering/lecturer/roster mapping | `/t/:slug/university/offerings` | Academic admin/lecturer | 19 |
| HE-03 | Semester grade report, lock/correction and CSV exchange | `/t/:slug/university/grades` | Academic admin | 19,30 |

### FE11 — Corporate & community

Dependencies: FE06, FE08.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| CP-01 | Employee groups and onboarding/SOP paths | `/t/:slug/corporate/groups` | L&D admin | 20 |
| CP-02 | Training assignment/deadline/completion rules | `/t/:slug/corporate/assignments` | L&D admin | 20 |
| CP-03 | Competency matrix & compliance report | `/t/:slug/corporate/competencies` | L&D/supervisor | 20 |
| CP-04 | Supervisor scoped team dashboard | `/t/:slug/corporate/team` | Supervisor | 13,20 |
| CM-01 | Community feed/forum/post/thread | `/t/:slug/community` | Eligible member | 21,26 |
| CM-02 | Group detail/membership/events | `/t/:slug/community/groups` | Eligible member | 21,26 |
| CM-03 | Points/badge/opt-in leaderboard | `/t/:slug/community/achievements` | Eligible member | 21 |
| CM-04 | Report/block/moderation/appeal queue | `/t/:slug/community/moderation` | Moderator/member | 21,28 |

### FE12 — Reporting, integrations & automation

Dependencies: FE03, FE07, FE09, FE10, FE11.

| ID | Family | Web route | Role | FR references |
|---|---|---|---|---|
| RP-01 | Learner/course/cohort/branch analytics | `/t/:slug/reports` | Scoped admin/instructor | 13 |
| RP-02 | Attendance, completion, scores/export job | `/t/:slug/reports/exports` | Scoped admin | 13,30 |
| IN-01 | API credentials/webhooks/integration logs/retry | `/t/:slug/integrations` | Authorized admin | 30 |
| IN-02 | Import/export mapping/validation/job status | `/t/:slug/integrations/imports` | Authorized admin | 30 |
| AT-01 | Automation rule templates/preview/toggle | `/t/:slug/automation` | Authorized admin | 31 |
| AT-02 | Automation run history/errors/retry | `/t/:slug/automation/runs` | Authorized admin | 31 |

### FE13 — Cross-module frontend closure

Dependencies: FE00–FE12.

Reconcile 96/96 families and all applicable variants, 14 J / 17 F, FR/BR and tests; regress roles/branches/tenant templates; inspect screenshots at agreed viewports; check no broken links, inaccessible controls, stale contexts or production fixture imports; document backend handoff and every pending integration. Run full FE test suite and capture evidence. Stop at FE-only handoff; no G0–G5 self-approval.

## Closure contract (every FE package)

1. Record family variants, actual routes, actions, permissions, state matrix, FR/BR/J/F/test mapping and proposed data interface before coding. Assign disjoint file ownership.
2. Implement via shared tokens, primitives and feature modules. Use mock-only adapters for missing Go APIs and render unresolved policy/provider actions disabled with reason. No fake provider success; exercise deterministic scenario transitions in test/demo only and label evidence.
3. Run typecheck, lint, token and architecture checks, unit/component tests and focused Playwright scenarios. Capture responsive evidence at source-design breakpoints; include keyboard, focus, errors, loading/empty/denied, tenant switching and reduced motion as relevant.
4. Independent review of actual diffs, screenshots and logs. Fix and rerun affected tests. Record exact commands, exit status, artifacts and limitations.
5. Mark FE_VERIFIED_MOCK only when scoped criteria pass; partial families stay PARTIAL/BLOCKED with exact remaining variants. All real backend/provider, production security and native mobile tests remain NOT_RUN or BLOCKED. Keep WP and global gate statuses unchanged.

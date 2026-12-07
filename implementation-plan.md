# implementation-plan.md — Dexotic Universal LMS

| Metadata | Nilai |
|---|---|
| Version | 1.0 — kandidat technical delivery baseline |
| Date | 3 Desember 2026 |
| Sources | PRD.md, DESIGN.md, app-flow.md, testing-guide.md |
| Release | Semua FR-01–31 dalam satu commercial v1.0; internal increments only |
| Status | PLANNED; G0–G5 belum disetujui; belum ada repo aplikasi atau runtime evidence yang diperiksa |

## 1. Execution contract

PRD adalah sumber product scope; DESIGN menentukan 96 screen families, token dan behavior; app-flow menentukan route, J01–14 dan F01–17; testing-guide menentukan test obligations dan gate. Dokumen ini mengusulkan implementasi, bukan mengganti requirement atau mengesahkan provider/default [A]/[G]. D01–D14 tetap berlaku. P1 adalah urutan internal, bukan fitur optional untuk release. Semua enam template sektor, AI native, upload/embed/internal live, web dan Flutter, serta white-label add-on tetap scope. Scope change memerlukan owner-approved change request, revisi sumber dan regression impact. Jangan mulai feature coding sebelum approval sesuai G0/G1; technical spikes yang tidak mengubah baseline hanya setelah izin eksplisit. Jika repository sudah ada, audit dulu; struktur di bawah bukan instruksi menghapus atau menimpa existing work.

## 2. Target architecture

```mermaid
flowchart TD
  W[Next.js web: public / platform / tenant] --> E[HTTPS edge / API gateway]
  M[Flutter universal / white-label] --> E
  E --> API[Go API: modular monolith]
  API --> ID[OIDC identity adapter]
  API --> DB[(PostgreSQL + RLS)]
  API --> C[(Redis: scoped cache / jobs)]
  DB --> O[Transactional outbox relay]
  O --> Q[Worker runtime]
  Q --> DB
  Q --> C
  API --> S[Signed object storage / CDN]
  Q --> S
  Q --> V[Scan / transcode / captions]
  API --> L[SFU / TURN / room token]
  W --> L
  M --> L
  L --> R[Recording / egress]
  R --> S
  Q --> AI[Approved AI adapter + retrieval]
  AI --> DB
  Q --> P[Payment / email / push adapters]
  P --> E
  API --> T[Telemetry / redaction / alerts]
  Q --> T
```

Confirmed: Go, Next.js/TypeScript, Flutter, PostgreSQL. Proposed: one monorepo, Go modular monolith, REST/OpenAPI, SQL-first migrations and generated typed queries (sqlc candidate), pgx, Redis/Asynq candidate, S3-compatible storage, pgvector candidate, separate API and worker deployables, separate media runtime. Libraries, versions, payment/identity/AI/media providers chosen at G1 after compatibility, security, cost and license review. No hard dependency on unapproved vendor; no microservice split per feature. SSR public catalog and authenticated web shell; server/API is authority, Next middleware and client controls are convenience only. Flutter uses same contract, semantic tokens and authorization, native interaction patterns.

### 2.1 Module boundaries and transaction ownership

Each module owns its tables, application services, validation, events and migrations. Other modules call typed application ports, never write foreign aggregates directly. Composition root wires dependencies; shared kernel limited to IDs, time, money, error, transaction, tenant context, pagination and event envelope. Use same database transaction for invariants spanning enrollment/capacity or payment/entitlement where needed; asynchronous outbox for replayable side effects. Event handlers idempotent; no distributed transaction assumption. Domain policy does not import transport/provider packages.

| Bounded context | Owns | Depends on |
|---|---|---|
| identity | global user/session, credential references, invitations | OIDC port, audit |
| tenancy | tenant, domain, membership, lifecycle | identity |
| organization | branch, department, group, role/grant | tenancy |
| entitlements | module DAG, capability/plan evaluation, branding | tenancy, organization |
| platform | admin/support/plan catalog operations | tenancy, entitlements, billing ports |
| saasbilling | plan versions, subscription, invoice, provider events, usage | tenancy, entitlements |
| content | course/version/section/lesson, media refs, prerequisite graph | entitlements, organization, media port |
| media | upload/quarantine/processing/playback and quota | tenancy, entitlements, usage |
| learning | offering/cohort/enrollment/progress/completion | content, organization, entitlements |
| assessment | bank/version, attempt, submission, grade revisions | learning, media |
| certification | template, issuance/revocation/verification | learning, assessment |
| communication | schedule, announcement, notification/preferences | tenancy, learning |
| commerce | listing, order, payment, refund, settlement, ledger | learning, billing-independent provider port |
| live | session, room roles/consent, attendance/replay | learning, media, communication |
| ai | conversation, job, knowledge chunk, credit reservations | content, learning, assessment, media, usage |
| school / highered / corporate | period, guardian/tuition, credit, training/competency respectively | organization, learning, assessment, certification |
| community | forum/group/event, moderation, points | tenancy, organization, learning |
| reporting | read projections and export job | scoped read ports/events |
| integration / automation | service credentials, webhook deliveries, import and rules | scoped application ports/events |
| privacy / audit / support | consent, privacy requests, audit, support access | policy ports, all modules supply auditable events |
| whitelabel | request, validated config, build/sign/release records | entitlements, tenancy, mobile pipeline |

Avoid dependency cycles: policy interfaces in owning domains, event consumers for reporting/notifications/automation, composition root for orchestrated cross-domain workflow. Privacy eligibility and consent shared via explicit policy API, not circular imports. AI exam restriction always queries authoritative attempt state; AI never has privileged write tools.

## 3. Proposed repository layout

```text
dexotic-lms/
  docs/                       # approved copies; retain original names and reference image
    PRD.md DESIGN.md app-flow.md testing-guide.md implementation-plan.md
    references/
    decisions/                # ADRs, review log, change requests
    contracts/                # role/action, event, module, lifecycle, fixture contracts
  apps/
    api/                      # Go entry point + composition root
    worker/                   # Go entry point + workers
    web/                      # Next.js app router; source folders by domain
      app/                    # route groups for public/platform/tenant/auth
      features/ components/ lib/ styles/ tests/
    mobile/                   # Flutter app; feature packages and secure storage
      lib/ test/ integration_test/ android/ ios/
  internal/
    platform/ identity/ tenancy/ organization/ entitlements/ saasbilling/
    content/ media/ learning/ assessment/ certification/ communication/
    commerce/ live/ ai/ school/ highered/ corporate/ community/
    reporting/ integration/ automation/ privacy/ audit/ support/ whitelabel/
    shared/                   # small kernel, infrastructure ports/adapters
  contracts/
    openapi/v1.yaml           # reviewed source contract
    events/ module-registry/ permissions/
  packages/
    web-api-client/ design-tokens/ # generated client and shared token source
  db/
    migrations/ queries/ fixtures/
  infra/
    compose/ deploy/ observability/ media/ backup/
  qa/
    cases/ fixtures/ e2e/ load/ ai-eval/ evidence/
  scripts/                    # deterministic setup/CI/seed/release helpers
  .github/workflows/           # candidate CI if GitHub used
  go.mod go.sum Makefile README.md .env.example
  PROGRESS.md tasks.md delivery-gates.md
```

Folder names are candidates. A single Go module until there is reason for separate modules; Go executable entrypoints can move to cmd/ after ADR, never duplicate runtimes. Flutter generated client located under mobile package; do not commit real signing keys, provider secrets or customer data. Root docs can stay root if existing repo uses that convention; record canonical paths and avoid dual sources. Generated artifacts are regenerated with pinned tooling, checked for diff; do not hand-edit generated code.

## 4. Data and migration blueprint (G1 contract required)

### 4.1 Schema inventory / aggregate ownership

This is a logical table map, not executable DDL. Every tenant-scoped table includes `tenant_id NOT NULL`, PK/unique pair `(tenant_id,id)` and composite foreign keys to tenant resources (global users referenced through membership). Additional branch scope is explicit and enforced by resource policy. Use UUID/opaque IDs candidate, timestamptz UTC, integer money in currency minor units (IDR integer rupiah), version columns for concurrent mutations. Soft archive only where specified; retention deletion/anonymization by approved workflow.

| Migration group | Candidate tables / invariants |
|---|---|
| DB01 identity/platform | users, identity_links, sessions, tenants, domains, memberships, invitations, platform_audit; unique verified issuer+subject, tenant slug/domain, tenant+user; hashed invite/token references |
| DB02 organization | branches, departments, groups, group_members, roles, permissions, role_grants, guardian_links, consent_records; grant scope/subject validation and last-owner transactional guard |
| DB03 billing/entitlement | module_definitions, module_dependencies, plan_versions, plan_modules, tenant_modules, platform_subscriptions, platform_invoices, platform_payments, platform_payment_events, usage_events, usage_reservations; immutable plan/price snapshot, unique provider event/ref, no cycles |
| DB04 media/content | media_assets, upload_sessions, scan_results, course, course_versions, sections, lessons, prerequisites, content_media_refs; version-pinned relations, immutable published version, ready-only asset references on publish |
| DB05 learning | offerings, cohorts, offering_scope, enrollments, seat_reservations, progress_events, learning_progress, completion_snapshots, bookmarks; active entitlement uniqueness, capacity locked, idempotent progress |
| DB06 evaluation | question_banks, question_versions, assessments, assessment_versions, attempts, attempt_answers, submissions, rubrics, grade_revisions, exam_incidents; attempt number uniqueness, immutable deadline snapshot, answer version conflict, no duplicate finalization |
| DB07 communication/cert | schedules, announcements, notifications, notification_preferences, certificates, certificate_templates; dedup recipient/event, opaque unique verifier, revocation retained |
| DB08 commerce | catalog_listings, listing_versions, orders, order_lines, course_payments, commerce_payment_events, refunds, settlements, commerce_ledger, promo_redemptions; separate SaaS tables and reference namespaces, one grant/order line, append-only monetary records |
| DB09 live | live_rooms, room_participants, recording_consents, session_events, attendance_records, recordings; unique event/provider identifier, tenant room binding, replay asset ACL |
| DB10 AI | ai_conversations, ai_messages, ai_jobs, knowledge_sources, knowledge_chunks, ai_usage, ai_credit_reservations; tenant/course/version ACL, embedding index isolation, unique request charge, provenance and revocation |
| DB11 extensions | academic_years, class_sections, report_cards, tuition_invoices, tuition_payments; study_programs, semesters, credit_units; competencies, training_assignments; discussions, moderation_cases, community_events, membership_plans, point_events; period snapshot and adjustment audit |
| DB12 operations | report_exports, import_jobs, import_rows, service_credentials, webhook_deliveries, automation_rules, automation_runs, support_cases, support_access_grants, privacy_requests, tenant_audit, outbox, consumer_inbox, white_label_requests, builds; scoped artifact access and idempotent consumers |

DB group indicates ownership and dependency, not mandatory migration filename or one giant migration. Shared outbox/audit plumbing introduced in DB01 even if listed with operations. Actual schema review includes ERD, indexes, FK/delete strategy, global vs tenant classification, retention, PII field inventory, cardinalities, race tests and forward/backward compatibility. Platform subscription tables may contain tenant_id but only platform/billing services access them through dedicated policies; tenant owner views explicit projections. No blanket superadmin bypass.

### 4.2 RLS and resource authorization

- Migration/owner role distinct from runtime role; runtime `NOBYPASSRLS`, not owner, FORCE RLS on private tables where appropriate. Public catalog/cert endpoints use narrow approved read projection/functions, never unrestricted tenant queries. Global identity uses explicit global access rules, not tenant policy accidentally applied to all users.
- In transaction set tenant context from verified membership/server authorization via `set_config('app.tenant_id', ..., true)`; unset context must deny. Connection pooling transaction-local reset tested, including rollback and failed requests. RLS predicate illustrative `tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid`; no permissive policy that null means all. Apply WITH CHECK as well as USING; test actual grants and policies, not only ORM filters.
- Authorization sequence: identity → tenant → membership → entitlement → action grant → branch/resource scope → state + safety/consent restrictions. Recheck on writes, async job start, result delivery, signed URL issuing, live token and AI citations. Never accept arbitrary request tenant_id as authority; slug resolves server-side. Scope every cache key, object path, vector index/filter, queue payload, export and push intent. Support sessions time-bound, explicit approval/audit and no unrestricted content access.
- Unique constraints and locks: last owner transfer, slug, capacity, payment replay, attempt finalization, grade revision, certificate issuance, AI reservations and subscription usage. Prefer atomic update with predicate/optimistic concurrency or row locking; retry serialization errors safely. External calls outside long DB locks; reconcile durable intents. Test independent concurrent transactions and failure between persist and dispatch.

### 4.3 Migration lifecycle

Expand → migrate/backfill in scoped batches → verify constraints/counts/tenant isolation → cut over versioned app → contract only after mobile/client compatibility and rollback window. Run migration as one controlled deployment job with advisory lock. No destructive auto-down in production; restore/forward fix after review. Backups/PITR and object policy verified before destructive migration; rehearse staging from representative snapshot without real PII. Every DB change has migration test (fresh, upgrade, data preservation, rollback strategy) and compatibility check. Record SQL checksums, migration version, execution duration and run ID.

## 5. API and event contracts

Routes below are candidate API groups; app-flow UI routes remain canonical and separate. G1 requires concrete OpenAPI operation IDs, request/response schemas, errors, permission, scopes, status codes, idempotency, pagination, examples and test IDs. REST JSON, `/api/v1`; authenticated tenant routes `/api/v1/tenants/{slug}/...`, platform `/api/v1/platform/...`, global `/api/v1/account/...`, public `/api/v1/public/...`. Browser cookie/CSRF vs mobile OIDC PKCE/token flow ADR A13; never token in URL or plaintext storage. Webhooks verify raw-body signature and provider configuration; no browser redirect fulfillment. Use opaque cursor with stable ordering/filters, bounded page sizes, correlation IDs, structured safe errors, `Retry-After` on throttle, idempotency key for risky POSTs; replay mismatched body/key rejected. Use If-Match or explicit version for mutable drafts/answers/grading. Async tasks return durable job ID, 202 and scoped poll/stream; AI stream SSE candidate, RTC signaling provider; event access checked server-side. Deprecation policy and minimum supported app version reviewed before breaking changes.

| Contract family | Candidate resources | Mandatory invariants |
|---|---|---|
| global/account | sessions, memberships, invitations, context, privacy requests | MFA/re-auth, verified identity, switch clears stale context |
| platform | tenants, plans, module catalog, invoices, support, audit, build requests | separate privileged policy, redacted tenant data |
| tenant core | branches, groups, role grants, members, branding, domains, modules, usage, subscription | explicit scope, dependency DAG, no paid rights silently removed |
| learning | courses/versions/lessons, offerings/cohorts, enrollments, progress | pinned version, capacity, prerequisites, access |
| assessment | banks, assessment versions, attempts/answers/submit, assignments/grades | server timer, idempotent submit, human review, answer key guard |
| certificate/report | certificates, reports, export jobs; public verify | eligibility, scoped export, minimal public response |
| commerce | storefront/listing, quotes, orders, payments, refunds | immutable quote, verified payment, separate ledger |
| media/live | uploads/complete/status/playback, rooms/tokens/attendance/replay | scan, quota, token/consent, no unauthorized playback |
| AI | jobs, threads/messages/stream, usage, source retrieval | exam/age/ACL policy, verified citations, editable drafts |
| sector | school, university, corporate, community, exams | shared learning engine, scope and versioned period/competency |
| operations | notifications, integration credentials/import, webhooks, automation, support, white-label | scoped jobs, redaction, consent/opt-out and signed release |

Event envelope candidate: `event_id`, `event_type`, `schema_version`, `tenant_id` (null only for explicitly global events), `aggregate_id`, `aggregate_version`, `occurred_at`, `actor_ref`, `correlation_id`, minimal payload. Sample types: TenantProvisioned, MembershipRevoked, EntitlementChanged, CoursePublished, EnrollmentActivated, AttemptFinalized, GradePublished, CompletionAchieved, CertificateIssued, PaymentVerified, RefundConfirmed, MediaReady, LiveEnded, AIUsageReconciled, PrivacyRequestCompleted. Separate payment types/namespaces for SaaS and commerce. Outbox persisted with source state, relay at-least-once, consumer inbox unique `(consumer,event_id)`, exponential backoff/jitter bounded retries, DLQ and authorized replay, order-sensitive consumers compare aggregate version/reload truth. No raw prompt, child data, token, payment details in event envelope. Document event owner, schema, retention, replay semantics and consumers before implementation.

## 6. Shared design and client implementation

- Use DESIGN tokens and supplied Uxera reference; semantic colors, Inter candidate, thin-outline icon candidate Raut pending license. No copied branding; no generic gradient SaaS layout. Establish component gallery and screen-state variants before assembling modules. Learner desktop has compact grouped sidebar, progress/tasks/statistics and docked AI; management uses relevant operational view. Responsive AI panel collapses to accessible overlay/full-screen on mobile per DESIGN; never cover exam controls.
- Generate route inventory from app-flow §7 and preserve all screen IDs in tests, component stories, design handoff and evidence. Guard routes by effective capability; unauthorized deep links generic, pending/disabled/locked states distinct. Breadcrumb context, tenant/branch/mode selector, safe return intent. Navigation from module registry and effective permissions, not tenant-specific forks.
- Web: feature ownership per domain, server data/query cache scoped by tenant+membership+branch+context generation; cancellation and stale-response rejection on switch. Do not persist protected data in browser shared caches. No optimistic success for payment, exam submission, grade publish, provisioning, recording or AI publish. URL state for safe filters/pagination, accessibility and locale fallback per DESIGN.
- Flutter: feature-scoped repositories over generated API client, secure token storage, tenant-keyed local storage, purge on logout/revoke/switch, discard old streams. Native deep links, push, biometric device auth only if approved (not proctoring), offline read/draft only within approved policy; no offline premium downloads or high-stakes exam. Instructor minimum live host/roster/basic review; full admin authoring web only. Android/iOS physical device evidence required.
- White-label: schema-validated config includes name/icon/theme/domain/tenant binding, accessibility contrast, store metadata, signing ownership. Build reproducible variants from same commit; no tenant secrets in binary, no code forks, no bypass of policy. Universal app remains fallback; customer-specific app approval separate.

## 7. Work packages / dependency graph

Work packages are vertical slices, not separate public releases. Each primary FR mapped exactly once below; cross-cutting work and tests re-enter throughout. Every WP includes Go API+DB, web/mobile where applicable, OpenAPI, tests, audit/telemetry, source mappings and handoff. Dependencies refer to accepted scoped contracts/implementation (not necessarily global G2). Before coding, split each WP into subtasks for every FR acceptance clause and mapped screen; do not mark FR closed from a single example. Integration changes require owning WP review.

| WP | Primary FR ownership | Depends on | Deliverable / closure emphasis |
|---|---|---|---|
| WP00 | — | G0 approval | Audit repo, ADRs, component gallery, contract skeleton, CI local env, fixtures, threat model, G1 review; no product implementation approval implied |
| WP01 | FR-02, FR-03, FR-04 | WP00/G1 | Global identity, self/assisted onboarding, tenant/branch roles, MFA, two-tenant isolation; J01–03, F03/F17 |
| WP02 | FR-01, FR-05, FR-06, FR-29 | WP01 | Platform console, module DAG, branding/domain, 14-day trial, pricing version/usage, signed billing and dunning; J12, F01/02/04/16 |
| WP03 | FR-15 | WP01/02 | Direct upload, quarantine scan, transcode/playback, embed, quota; real adapter path and failure recovery |
| WP04 | FR-07, FR-08, FR-09 | WP01/02/03 | Course builder, immutable version, offering/cohort, free/private/paid eligibility interface, player and progress; J04/05 |
| WP05 | FR-10, FR-11, FR-22 | WP04 | Assessment, assignment, CBT, server timer, autosave, incident/manual grade, result release; EXAM suites |
| WP06 | FR-12, FR-13, FR-14 | WP04/05 | Calendar/reminders, scoped reports, completion/certificate issuance and verify; dedup/export |
| WP07 | FR-17 | WP02/04 | Tenant storefront, cart/checkout, verified payment, entitlement/refunds/settlements; J06, PAY; real sandbox plus G4 merchant review |
| WP08 | FR-16 | WP03/04/06 | Internal live room, moderation, consent, recording, attendance/replay; J07, LIVE suites; approved provider path |
| WP09 | FR-23, FR-24, FR-25 | WP02/03/04/05 | AI author, grounded tutor, question drafts, model allowlist, usage caps, safety/citations; F06–08, AI suite |
| WP10 | FR-18, FR-19 | WP04/05/06/08 | School guardian/period/attendance/rapor/SPP, university program/semester/SKS/export; J08/09; basic academic exchange, no ERP |
| WP11 | FR-20, FR-21 | WP04/05/06/08 | Corporate training/competency and community groups/event/moderation; J10/11; child privacy controls |
| WP12 | FR-26 | WP01–11 (incremental integration) | Universal Flutter learning, assessments/live/AI/community/commerce policy/deep links; real devices and tenant isolation |
| WP13 | FR-27 | WP02/12 | White-label request/quote/config/build/sign/submit checklist; J13; pipeline tested, G4 store review |
| WP14 | FR-28 | WP01–13 (incremental controls from WP01) | Privacy/support/audit/export/deletion/consent, retention, incident, backup/restore; J14; never defer isolation until this WP |
| WP15 | FR-30, FR-31 | WP01–11/14 (contracts earlier) | REST integration/CSV migration/webhooks, template automation, opt-out, delivery replay; F11/12 |
| WP16 | — | WP01–15 | Cross-module regression, all 6 templates, actual provider integration, NFR, cost, ops, pilot, G2/G3/G4/G5 evidence |

```mermaid
flowchart LR
 A[WP00 G0/G1] --> B[WP01 identity/org]
 B --> C[WP02 platform/billing]
 C --> D[WP03 media]
 D --> E[WP04 learning]
 E --> F[WP05 evaluation]
 F --> G[WP06 cert/report]
 E --> H[WP07 commerce]
 G --> I[WP08 live]
 F --> J[WP09 AI]
 G --> K[WP10/11 sectors]
 I --> K
 H --> M[WP12 mobile closure]
 J --> M
 K --> M
 M --> N[WP13 white-label]
 N --> O[WP14 privacy closure]
 O --> P[WP15 integration/automation]
 P --> Q[WP16 release readiness]
```

Graph is summarized; table dependencies authoritative. Mobile scaffolding after WP01 scoped contracts, incrementally integrate each domain; WP12 closure waits for full relevant APIs. Similarly audit/consent, provider spikes, privacy and integration contracts start at WP00; WP14/15 close end-to-end workflows, not introduce fundamental controls late. No prerequisite bypass just to show a demo.

## 8. Parallel delivery and ownership

| Workstream | Owned paths / responsibility | Parallel start condition |
|---|---|---|
| Foundation/architecture | contracts, shared kernel, tenancy, migration registry, CI, local env | G0/G1 work only as authorized |
| Product design/web shell | DESIGN gallery, tokens, route guards, reusable UI and screen states | approved token and role/navigation contracts |
| Backend domain | owning module services, queries/migrations, API, workers | dependency contracts accepted; unique migration IDs reserved |
| Web features | apps/web/features/<domain>, route family, integration tests | reviewed OpenAPI + UI states; mock adapter allowed only for prototype |
| Flutter | apps/mobile feature folders, native permissions/device tests | identity/scope contracts then incremental API fixtures |
| Media/AI/payment | own adapter ports, real sandbox, benchmark/cost/security | provider decision and budget authorization; no shared production credentials |
| QA/security/ops | qa, infra, independent review, test evidence | fixture and contract approved; continuous throughout |

For one developer these are sequential roles, not assumed headcount. With multiple agents/people: assign one writer per path/domain; separate worktrees/branches if Git exists, integration owner coordinates shared files and migrations. Contract-first PR reviewed before consumers code. Mock adapter uses same schema, visible mock status and deterministic error fixtures; no mock payment/AI/live evidence accepted as production. Integrate and rebase in small batches; no agents autonomously rewriting PRD/tokens, API clients or migration history. Stop and report conflict instead of overwriting another workstream. Protect accepted baseline using commit/diff or file hashes if not Git. Any cross-WP change requires owner and regression impact. A12 staffing/budget unresolved; no schedule commitment.

## 9. Detailed delivery sequence and task checkpoints

| Stage | Internal milestone | Tasks and review checkpoint |
|---|---|---|
| S0 | Product baseline | Confirm A01/A07/A08/A12 and owner approval G0; inventory existing repo, toolchain, constraints, no changes until authorized |
| S1 | Contract/design baseline | WP00: component/state gallery, 96 route/screen map, role/action matrix, module graph, ERD, OpenAPI, fixture contracts, threat model, cost envelope, ADRs; G1 owner + design/technical review |
| S2 | Platform foundation | WP01–02: provision real DB/RLS, identity/invites, tenant+branch context, admin/billing/entitlements, module navigation; seed A/B, signed provider simulator then approved sandbox; isolation/payment smoke |
| S3 | Learning vertical slice | WP03–06: upload → publish → enroll → player → assessment → grade → completion/certificate; web/mobile integration; verify actual state transitions and version snapshots |
| S4 | Commerce/media/AI | WP07–09 parallel after dependencies; separate ledger and grants, SFU and recording, permission-filtered tutor/authoring; benchmark and real sandbox; no disabled substitute |
| S5 | Sector coverage | WP10–11: six template smoke and distinct school/university/corporate/community workflows, training/creator via core/commerce; review role/guardian/period and export |
| S6 | Native and ecosystem closure | WP12–15: devices, white-label builds, privacy workflows, integrations/automation; run every FR/BR/J/F/UI applicable test and G2 review |
| S7 | Operational and external | WP16: full mixed load, AI human eval, RTC benchmark, security review, restore, incident, monitoring, cost, legal, store, provider; G3/G4, pilot and G5 owner release decision |

S stages are execution order and may overlap for scoped contracts; no commercial partial release. Prior PRD planning envelope 12–18+ months for one full-time developer may be exceeded; re-estimate at G1 with actual staffing, backlog and provider spikes. Do not assign fictional dates, sprints or velocity. Keep staging/pilot separate from commercial production. G0/G1 can approve candidate contract baselines with tracked remaining decisions at original deadlines, not external compliance by implication.

### 9.1 Standard WP task template (copy to tasks.md on execution)

```text
WPxx-Tyy | owner | scope paths | FR/BR/J/F/NFR/UI/case IDs
Dependencies and approved contract versions:
Acceptance clauses (each explicit):
Backend/domain/migration changes:
Web/mobile route and state variants:
Positive and negative tests + fixture:
External adapter mode and limitations:
Security/tenant/role/branch/consent checks:
Commands, actual exit codes, evidence paths:
Regression baseline and diffs:
Status: PLANNED / BLOCKED / IN_PROGRESS / REVIEW / ACCEPTED
Open decisions / risk / rollback / next authorized step:
Reviewer and approval record:
```

Completion criteria per slice: implementation satisfies all mapped acceptance clauses, review of migration and contract, unit/integration actual DB, relevant web/native E2E and negative evidence, no new regression, observability/audit, accessible states, documented errors and rollback, actual build/test output, reviewer acceptance. No mock-only closure or self-approved gate. Update progress, tasks, evidence, decision register without changing source baseline. If dependency unresolved, report BLOCKED and only proceed independently authorized scope.

## 10. Development environment, CI and testing harness

Use reproducible, version-pinned toolchain after ADR review. Local Docker Compose starts PostgreSQL (real RLS roles), Redis, object-storage emulator, mail sink, API/worker and optional provider simulators; RTC/AI/payment sandbox opt-in with approved test credentials and cost cap. Separate local, CI, staging, pilot, production projects, buckets, DB roles, queues, domains, provider merchant/app IDs. `.env.example` documents required variable names only; inject secrets via CI/secret manager, rotate and redact. Seed fictional fixtures from testing-guide §3: A/B canaries, multi-membership different roles, branch scope, all six templates, immutable versions, last seat, expired attempt, payment events, AI sources, guardian and recording consent. No real child/customer PII. Test observer role limited to isolated environment.

Candidate Make targets (create and verify before claiming runnable):

| Command | Planned responsibility |
|---|---|
| `make bootstrap` | Pinned dependencies, generate clients, local config validation |
| `make dev-up` / `make dev-down` | Local services start/stop without silently deleting volumes |
| `make migrate` / `make seed-test` | Controlled migration and deterministic isolated fixtures |
| `make lint` | Go vet, web lint/typecheck, Flutter analyze, formatting and secret scan |
| `make test-unit` | Go unit/race, web component, Flutter widget |
| `make test-integration` | Real PostgreSQL/queue/storage integration, replay, migrations, RLS |
| `make test-contract` | OpenAPI/schema compatibility and client drift |
| `make test-e2e` | Playwright against API, all applicable flows, screen-state evidence |
| `make test-mobile` | Flutter integration tests on named device; no simulator-only release claim |
| `make test-security` | Dependency/SAST/DAST authorized staging, negative role/tenant matrix |
| `make test-ai` / `make test-live` | Approved provider real evaluations, cost controls and explicit consent |
| `make test-load` / `make test-restore` | Staging-only mixed load and isolated backup recovery |
| `make verify-release` | Evidence manifest and gates completeness, no auto-approval |

No command is tested or exists yet by virtue of this plan. Final commands must be recorded from repo, use lockfiles, fail nonzero on blocking error, never silently skip required cases. Use `go test -race ./...`, `go vet ./...`, web scripts and `flutter analyze`/`flutter test` as candidate underlying commands. Build once, promote signed/identified artifacts across environments, attach SBOM and provenance if approved. CI tiers follow testing-guide §12; contract/DB regressions run on merge, provider/device/load/restore and human reviews before relevant gates. Use fixture version and independent expected oracle, not response-derived expectations. Test coverage reports distinguish planned, implemented, executed, passed, failed, blocked and N/A with reviewer. `NOT_RUN` remains initial status.

## 11. Deployment and operational architecture

- Runtime: reverse proxy/TLS and verified tenant domains; Next.js web, API, worker separately deployable; PostgreSQL primary with encrypted backups/PITR; Redis with bounded memory and queue recovery; object storage private with signed access/CDN; media plane with region/ICE/TURN/egress topology approved under A05. Initial infrastructure sized from measured load/cost, not invented vendor quote. No production use of dev simulator or credentials.
- Migrations staged with compatibility and restore plan; canary/internal staged deploy, verify readiness/health and synthetic workflows, then promote after owner authorization. Roll back application to compatible artifact only; state migrations forward-fix or restore by reviewed runbook. Feature flags used for internal testing and emergency kill-switch, not hide missing commercial scope; entitlement state and paid obligations protected. Mobile minimum version and backward compatibility for older installed clients.
- Observability: correlation ID across API/job/provider, OpenTelemetry candidate, structured redacted logs, p95/error rate, DB connections/lock waits, queue age/retries/DLQ, storage/transcode failures, payment mismatch/reconciliation, AI credits/latency/unsafe feedback, live join/recording success, mobile crash rate and tenant isolation alerts. Do not use high-cardinality tenant/user labels in shared metrics; tenant diagnostics authorized and access-controlled. No raw tokens, prompts, child data, payment credentials or signed URLs in telemetry.
- Runbooks: tenant isolation incident (contain, revoke, preserve minimal evidence, notify responsible owner/legal, assess recovery), payment discrepancy (freeze affected grant/refund mutation, reconcile provider, audit), exam outage (preserve acknowledged answers, incident review and approved accommodation), AI policy/cost breach (disable affected provider/feature safely and reconcile), RTC disruption (record failure, reconnect or approved attendance alternative), data restore and retention/legal hold. Set named on-call owner, severity, escalation and RPO/RTO validation at G3; no claimed SLA without observed data.
- Daily reconciliation for payment flows, usage accounting, stuck jobs; periodic restore drill and credential rotation under approved operational policy. Track storage/transcode/CDN/RTC/TURN/recording/AI/provider cost separately from subscription revenue and staffing. Trial caps, finite usage, quota and abuse controls before external pilot. A02/A10 must resolve cost envelope/pricing as specified in PRD; estimates remain hypotheses.

### 11.1 NFR evidence checklist

Use testing-guide methods and workload definitions, without changing acceptance thresholds. NFR-01 isolation: zero unauthorized access. NFR-02 availability 99.5% pilot monthly target, not a measured SLA. NFR-03 p95 ≤500 ms core reads, ≤1 s writes. NFR-04 500 concurrent sessions inclusive of 200 timed attempts plus 5×50 live participants (record overlap). NFR-05 RPO ≤1 h/RTO ≤4 h core. NFR-06 no lost acknowledged exam answers or duplicate finalization. NFR-07 zero duplicate entitlement/ledger mutations. NFR-08 grounded correctness ≥90%, appropriate uncertainty ≥95%, zero leakage in evaluation set; human reviewer. NFR-09 p95 AI first text ≤5 s. NFR-10 eligible live joins ≥98%, p95 ≤8 s under defined network. NFR-11 accessibility key web flows WCAG 2.2 AA target plus native semantics. NFR-12 pilot crash-free sessions ≥99.5%. NFR-13 security findings per PRD, no unresolved critical privacy/payment/isolation. NFR-14 complete privileged audit. All candidate targets subject to original review; report sample size, environment, actual observed value and failures, no pass from synthetic UI alone.

## 12. Release governance and decisions

| Gate | Evidence required / owner |
|---|---|
| G0 | Owner-approved product baseline, scope/decision register, budget/staffing and default policy review; product owner |
| G1 | DESIGN/app-flow coverage, design review, actual role/action/module/route/API/ERD/fixture contracts, threat model, vendor candidates and cost envelope; owner + design/technical reviewers |
| G2 | FR-01–31 complete, all 65 applicable business-rule obligations, J01–14/F01–17 and 96 screen families, real integration and native device tests; engineering/QA |
| G3 | NFR, security, AI human review, payment/CBT integrity, load, restore, monitoring, cost and incident evidence; security/ops reviewer |
| G4 | EXT-01–04 legal/child/AI/media/privacy, merchant/seller and mobile store readiness per testing-guide; owner + qualified reviewers/providers |
| G5 | All modules operational within approved scope, no S0/S1 blocker, accepted remaining risks, pilot/support/onboarding/pricing evidence; product owner only |

Gate evidence directory follows testing-guide. `delivery-gates.md`: gate, scope, baseline commit/spec hash, evidence links, unresolved blockers, reviewer, timestamp, approval status. `PROGRESS.md`: actual accepted WP/task, verified tests, baseline diffs, blockers, next authorized scope. `tasks.md`: detailed task records. Every gate starts PENDING; no AI-generated reviewer approval. Stop for explicit approval; if external feature blocked, escalate to owner for resolution or approved scope change, never disguise missing capability as mock success. Separate white-label customer store approval from universal release. Do not claim implementation, compliance or live availability from this document.

### 12.1 ADR / outstanding decision register

All source decisions remain open until their original deadlines. Proposed ADRs below are topics, not approvals; keep DS-01–11 and FL-01–09 linked in `docs/decisions/`.

| Source | ADR/topic | Deadline |
|---|---|---|
| A01 | Working title, locale/currency/timezone, geography | G0 name may remain TBD; locale G1 |
| A02 | Plan/usage/credit limits, cost envelope and pricing | G1 envelope; G5 pricing |
| A03 | Merchant/seller model, gateway, settlement and separated ledgers | G1 architecture; G4 |
| A04 | Native commerce policy, store billing/consumption mode | G1 design; G4 |
| A05 | SFU/LiveKit candidate, TURN, storage/CDN, recording, quota | G1 architecture; G3 capacity |
| A06 | AI model/provider allowlist, retrieval, privacy and child safety | G1/G4 |
| A07 | Trial/grace, capacity, access/refund/retention policies | G0/G1; legal G4 |
| A08 | Academic/SKS/SPP/report/export scope | G0 |
| A09 | White-label signing ownership, release/update responsibility, fees | G1/G4 |
| A10 | Load profiles, telemetry, SLA and cost benchmark | G3/G5 |
| A11 | Child/guardian consent, restricted AI/community, recording alternatives | G1/G4 |
| A12 | Staffing, budget, technical spike and pilot authorization | G0 |
| A13 | OIDC provider, MFA, session recovery/revocation | G1 |
| A14 | Residency, retention, deletion/legal hold and contracts | G1 architecture; G4 |

Additional technical ADRs proposed at G1: repository convention/toolchain, migration strategy, UUID/ID format, pgx/sqlc candidate, queue/outbox, vector storage, API/version/idempotency and error semantics, mobile cache/offline policy, deployment/CI, icon/font license. Document options, tradeoffs, owner, decision, date, impacted FR/BR/test and rollback. Keep all [A]/[G] in source tagged until approved; no hardcoded speculative values.

## 13. Traceability and baseline verification

Primary FR ownership is exclusive in WP table; all secondary tests and dependencies retained. Implementation tasks reference `TC-FR-xx-P/N`, corresponding rule obligations, J/F, screen IDs and `PERF-NFR-xx` from testing-guide. WP16 closure includes all suites (SEC, PAY, EXAM, AI, LIVE/MEDIA, operational, accessibility, external); planned coverage not measured coverage. Preserve 96 UI mappings in app-flow §7 rather than recreate divergent list. G1 generates actual API/action/DB contracts; current plan is not final schema or code.

Static source baseline (SHA-256):
- `PRD.md`: `185c47b5de2648bb79e3c9de75b6289cd4bf8cf0a34df6fd2421e59204471613`
- `DESIGN.md`: `1319cd018699dd49786997967ad3510cdf9648bc54f5d922ba62ad577decfd4f`
- `app-flow.md`: `89c2cacfeaae1eb14f37dbadd21c3b5108707926faa675a3aca1df003dfe6115`
- `testing-guide.md`: `dca2cfec2554692236901e9afb632b59172c26475b93624948b36cc091929989`

Static validation target: exactly 31 unique primary FRs, 17 work packages WP00–WP16, acyclic dependencies, no source hash changes; source inventory 65 BR, 14 NFR, 14 J, 17 F, 96 UI families. Actual runtime tests: 0. Next action: review G0 baseline and prepare execution prompt per PRD §17; prompt may be drafted now but execution requires explicit approvals. No development or commercial launch has been authorized by generating this plan.

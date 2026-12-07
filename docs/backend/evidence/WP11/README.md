# WP11 evidence — Corporate + Community

Date: 2026-12-06
Status: module implemented, migration applied to `dexotic_lms_dev` and
`dexotic_lms_test`, handlers mounted in `apps/api/main.go`, OpenAPI merged, and
the end-to-end script passes **79/79** against the real Go API, PostgreSQL and
learning. No G0–G5 gate is approved. Every endpoint is `x-provisional: true`.

## Scope verified

### Corporate

- Training programs, a tenant competency framework with an institution-configured
  scale, and ordered learning paths (`draft → active → archived`).
- A path holds required/optional items; an item without a linked course is kept
  but ignored by completion because there is nothing to measure.
- Assignments carry a server-owned due date; supervisors/admins assign, an
  instructor may assess only, and a learner may not extend their own due date.
- **Completion is derived, never posted.** `PathCompletion` reads
  per-course progress from the `corporate_course_completion` view (a
  `security_invoker` view over learning enrollments and required lessons).
  Completing an assignment with an incomplete derived path returns `409`; a path
  with nothing measurable reports 0, never a fabricated pass.
- Compliance (assigned/overdue/completed) and the retraining expiry from
  `validity_days` are computed at read time and never stored.
- Competency evidence requires a score inside the competency scale and an
  explicit source; an out-of-scale score is rejected (`400`), never clamped.
  A learner reads only their own evidence.
- Tenant RLS on all eight corporate tables and the completion view.

### Community

- Privacy-safe defaults: guardian consent **required** and leaderboard opt-in
  **off**; `NormalizeSettings` never silently flips either default.
- Groups with a join policy (`open` → active membership, `invite_only` →
  pending) and an archive lifecycle.
- Guardian-consent gate: a learner who has no active consent cannot join or
  post (`400`). Only staff may record consent; revocation blocks new content
  immediately while leaving existing content readable.
- Feed posts/replies with a configured length bound, and a per-group feed that
  hides moderated posts.
- Events with a server-validated time window (no event in the past) and RSVP;
  the RSVP map is visible to moderators only.
- Reports and moderation actions (`hide`, `dismiss`, …) with
  `ModerationEffect` mapping the action onto the target state; a learner cannot
  moderate.
- Leaderboard opt-in and points/badge tables exist, but no ranking or badge
  award endpoint is exposed yet (see deferred scope).
- Tenant RLS on all fifteen community tables and the membership view.

## Migration

`db/migrations/000016_corporate_community.sql` applied to both databases with
`psql -v ON_ERROR_STOP=1 -q -f` (exit 0 on each).

- Corporate base tables (8): `corporate_programs`, `corporate_competencies`,
  `corporate_paths`, `corporate_path_items`, `corporate_assignments`,
  `corporate_competency_evidence`, `corporate_groups`,
  `corporate_group_members`.
- Community base tables (15): `community_settings`, `community_groups`,
  `community_group_members`, `community_posts`, `community_events`,
  `community_event_rsvps`, `community_reports`,
  `community_moderation_actions`, `community_consents`, `community_blocks`,
  `community_points`, `community_badges`, `community_user_badges`,
  `community_leaderboard_optins`, `community_appeals`.
- Views (2, `security_invoker = true`): `corporate_course_completion`,
  `community_member_roles`.
- RLS policies (23): one `<table>_tenant_access` policy per base table using
  `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid` for
  `USING` and `WITH CHECK`.
- Checks: lifecycle enums, non-negative/positive scale bounds, unique
  `(tenant, path, learner)` assignment and `(tenant, group, learner)`
  membership, and consent policy names.

Observed after applying `000012`–`000016` to dev and test: **125 base tables, 9
views, 124 RLS-enabled relations, 148 policies**. The WP11 slice contributes 23
tables, 2 views and 23 policies; every sector table has a `dexotic_app` SELECT
grant, and `dexotic_app` has `rolbypassrls=false`, `rolsuper=false`.

## Composition-root wiring (lead-owned, applied)

- `corpAccessor` / `communityAccessor` adapt tenancy workspace resolution to each
  module's `WorkspaceAccess`.
- Corporate reuses `learningGate{svc: entSvc}` because corporate training
  depends on the `learning` module.
- Community uses a new `communityGate{svc: entSvc}` over the effective
  `community` entitlement; a missing module row or unmet dependency reports
  disabled and every route fails closed.
- `corpHandler.TenantRoutes(p)` and `communityHandler.TenantRoutes(p)` are
  mounted in `apps/api/main.go`.

## Defects found and fixed while verifying

None in WP11: once the handlers were mounted with their gates, the end-to-end
script passed **79/79** on the first wired run. During the same verification pass
two WP10 defects were found and fixed (report-card publish parameter count and
learner self-transcript access); see `docs/backend/evidence/WP10/README.md`.

## Commands and results (real)

Executed on 2026-12-06 from the repository root (`zsh`, PostgreSQL on `/tmp`).

| Command | Result | Exit |
|---|---|---|
| `gofmt -l apps internal/school internal/highered internal/corporate internal/community` | no output | 0 |
| `go build ./...` | no output | 0 |
| `go vet ./...` | no output | 0 |
| `go test -count=1 ./...` | all packages `ok` (0 FAIL lines) | 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_test?host=/tmp&sslmode=disable go test -count=1 -tags=integration -race ./internal/school/... ./internal/highered/... ./internal/corporate/... ./internal/community/...` | `ok` for each package (~1.2s) | 0 |
| `psql -d dexotic_lms_dev -v ON_ERROR_STOP=1 -q -f db/migrations/000016_corporate_community.sql` | applied | 0 |
| `psql -d dexotic_lms_test -v ON_ERROR_STOP=1 -q -f db/migrations/000016_corporate_community.sql` | applied | 0 |
| `node tools/guard-backend.mjs` | `backend guard: OK` | 0 |
| `npm run baseline:check` | `baseline: OK — 8 specifications unchanged` | 0 |
| `bash docs/backend/evidence/WP11/wp11-e2e.sh` | **79 passed, 0 failed** | 0 |
| Regression: WP07 / WP08 / WP09 / WP10 e2e | 53 / 92 / 53 / 93 passed, 0 failed | 0 |
| `bash -n docs/backend/evidence/WP11/wp11-e2e.sh` | no output | 0 |

## Test inventory (29 tests)

| Required test | Location | Coverage |
|---|---|---|
| Corporate domain rules | `internal/corporate/domain/corporate_test.go` | 7 tests: path ordering, derived completion, compliance/expiry, evidence scale, RBAC |
| Corporate transport httptest | `internal/corporate/transport/http/handler_test.go` | 5 tests: programs/competencies/paths/assignments/extension/evidence/overview, RBAC |
| Community domain rules | `internal/community/domain/community_test.go` | 9 tests: privacy defaults, join decision, consent gate, event window, moderation effect, post bounds |
| Community transport httptest | `internal/community/transport/http/handler_test.go` | 6 tests: settings, groups/join, consent, posts/feed, events/RSVP, reports/moderation |
| Integration + race (RLS isolation, cross-tenant denial) | `internal/corporate/infrastructure/postgres_test/rls_test.go`, `internal/community/infrastructure/postgres_test/rls_test.go` | 2 tests: tenant isolation and cross-tenant write rejection on every WP11 table/view |

## End-to-end flow (executed)

`docs/backend/evidence/WP11/wp11-e2e.sh` against the API on `:8099`,
PostgreSQL and `v0.0.11-wp10-wp11-provisional`:

1. Health, six accounts, `learning` and `community` modules, two published
   plans, corporate and community tenants with subscriptions and accepted
   members.
2. Corporate: program, competency, path (draft → active), assignment; learner
   extension denied (`403`), supervisor extension accepted; incomplete derived
   path refuses completion (`409`); learner assessing competency denied (`403`);
   supervisor records evidence; out-of-scale evidence rejected (`400`); learner
   reads own evidence and overview.
3. Community privacy defaults: consent required `true`, leaderboard opt-in
   `false`.
4. Join without consent refused (`400`); learner cannot record consent (`403`);
   guardian records consent (`201`, `community_participation`); join succeeds;
   member reads roster.
5. Member creates a post, feed shows one visible post; event create and RSVP;
   member reading the RSVP map denied (`403`), moderator allowed; report filing;
   moderation queue shows one open report; learner moderation denied (`403`);
   moderator hides the post and the feed drops it.
6. Guardian revokes consent; a new post is refused (`400`).
7. Second tenant: cross-tenant corporate overview, community overview and feed
   all denied (`404`).

## Contract

`docs/backend/contracts/wp11.openapi.yaml` was merged into
`contracts/openapi/v1.yaml`. WP11 adds 9 corporate paths / 10 operations and 15
community paths / 16 operations; the merged contract registers exactly the same
61 sector operations as the four handlers (generated route/contract diff: no
missing or extra entries). Module schemas are prefixed (`Corporate*`,
`Community*`, `Sector*`) and the fragment's `ErrorEnvelope` was replaced by the
canonical `Error` schema.

## Provisional decisions (documented, not G1 approvals)

| Decision | Value | Rationale |
|---|---|---|
| Path completion | derived from the learning completion view | a client-posted percentage could fake compliance |
| Completion with no measurable item | 0, not complete | never fabricate a pass |
| Competency scale | tenant-configured min/max | institution policy, not a hardcoded scale |
| Evidence source | explicit and required | an observation needs provenance |
| Community defaults | consent required, leaderboard off | privacy-safe for learners/children |
| Consent recording | staff records a verified guardian decision | provisional until a guardian-authenticated consent portal is approved |
| Consent revocation | blocks new content only | existing content stays readable; no retroactive deletion |
| RSVP map | moderators only | protects member attendance privacy |
| Moderation audit | every action stored in `community_moderation_actions` | traceability for trust-and-safety decisions |

## Out of scope / deferred

- Community leaderboard ranking, points accrual and badge-award endpoints (tables
  and opt-in flag exist; no ranking API yet).
- Community notifications/digests (needs the WP08 notification/queue contract).
- Corporate certification PDFs and external compliance reporting.
- Frontend corporate/community screens and tenant branding.

## Known blockers

1. **G1 approval.** No gate is approved; consent, moderation and completion
   policies above stay provisional.
2. **Community consent UX.** The provisional contract lets staff record the
   guardian decision; a guardian-authenticated portal needs a G1 product/legal
   decision.
3. **Leaderboard/badges.** Deliberately unwired until an approved ranking and
   anti-abuse policy exists.
4. **Notifications.** No delivery adapter is wired; nothing in WP11 sends a
   reminder or digest yet.

## Files

- `db/migrations/000016_corporate_community.sql`
- `internal/corporate/domain/corporate.go`,
  `internal/corporate/domain/corporate_test.go`
- `internal/corporate/application/ports.go`,
  `internal/corporate/application/service.go`
- `internal/corporate/infrastructure/postgres/repo.go`
- `internal/corporate/infrastructure/postgres_test/rls_test.go`
- `internal/corporate/transport/http/handler.go`,
  `internal/corporate/transport/http/handler_test.go`
- `internal/community/domain/community.go`,
  `internal/community/domain/community_test.go`
- `internal/community/application/ports.go`,
  `internal/community/application/service.go`
- `internal/community/infrastructure/postgres/repo.go`
- `internal/community/infrastructure/postgres_test/rls_test.go`
- `internal/community/transport/http/handler.go`,
  `internal/community/transport/http/handler_test.go`
- `apps/api/main.go` (composition-root wiring)
- `contracts/openapi/v1.yaml` (WP11 increment)
- `docs/backend/contracts/wp11.openapi.yaml`
- `docs/backend/evidence/WP11/README.md`,
  `docs/backend/evidence/WP11/wp11-e2e.sh`

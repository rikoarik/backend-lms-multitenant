# WP04 evidence — learning, offerings, enrollment and the learner player

Date: 2026-12-06
Status: core verified; paid enrollment is an interface only until WP07 checkout.
G0–G5 remain unapproved.

See the [2026-12-09 free-course checkpoint](free-course-journey-checkpoint.md) for conditional draft writes and the verified owner-to-learner browser journey against Go and disposable PostgreSQL.

## Scope verified

- Course authoring with mutable draft tables and immutable published versions
  (`courses`, `course_sections`, `course_lessons`, `lesson_blocks`,
  `course_versions`). A DB trigger rejects UPDATE/DELETE on published versions.
- Draft save with optional `baseVersionId`: a stale base is rejected ("published
  versions are immutable; edit the draft"), and publish re-checks
  `draft_revision` ("the draft changed while publishing; retry").
- Publish validation: objective, sections, lessons, media assets, image alt text,
  https embeds; publish creates the next version number and supersedes the prior
  one.
- Offerings (`course_offerings`) with mode/cohort/schedule/timezone/capacity/
  policy/access, derived `scheduled`/`active`/`full`/`closed` status and
  server-computed seats remaining.
- Enrollment lifecycle (`course_enrollments`): invite, enroll, waitlist, withdraw,
  revoke, with transitions validated in the domain and waitlist positions
  assigned by the server.
- Learner home (`my-learning`), player with media readiness through the
  `MediaReadiness` port, and progress sync (`lesson_progress`) with computed
  percent/label.
- Entitlement gate: learning actions require the `learning` module to be
  effective for the tenant (plan or core), enforced before any read or write.
- Tenant isolation through RLS on all eight learning tables, plus public-read
  policies limited to `visibility='public'` published courses and non-invite
  offerings.
- Live Next.js adapters for LR-01…LR-05 and LE-02/LE-04/LE-09.

Out of scope by decision: paid checkout, entitlement-to-payment linkage,
certificates and assessment grading (WP05/WP07). See ADR-006.

## Migration

`db/migrations/000008_learning.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -f`.

- 8 new tables: `courses`, `course_sections`, `course_lessons`, `lesson_blocks`,
  `course_versions`, `course_offerings`, `course_enrollments`, `lesson_progress`.
- Published-version immutability trigger (`course_versions_immutable`).
- Tenant RLS on every table, plus public-read policies for published public
  courses and open offerings.
- `db/migrations/000009_users_tenant_member_read.sql` restores the
  `users_tenant_member_read` policy that 000004 already defines, because the
  databases were migrated before that statement landed in the file. It is
  idempotent and keeps fresh installs identical.
- Test database state after `000001`–`000009`: **44 tables**, **43 RLS-enabled
  tables**, **67 policies** (WP03 baseline was 36 tables / 35 RLS-enabled /
  56 policies).

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test ./...` | EXIT 0 — incl. 12 new `internal/learning/domain` tests |
| `go test -tags=integration -race -p 1 ./internal/...` | EXIT 0 — 13 packages ok, incl. `TestLearningRLSTenantIsolation` as `dexotic_app` |
| `node tools/guard-backend.mjs` | OK — import boundaries, handler no direct SQL, domain no chi/pgx, `x-provisional`, config lint |
| `node tools/select-runtime.mjs live && npm --workspace @lms/web run typecheck` | EXIT 0 |
| `npm run verify` (demo restored) | EXIT 0 — 16 files / 166 tests |
| `npm run baseline:check` | EXIT 0 — 8 specifications unchanged |
| OpenAPI parse | 54 paths / 100 schemas, 15 learning paths, all provisional, `info.version: 0.0.5-wp04-provisional` |
| `bash docs/backend/evidence/WP04/wp04-e2e.sh` against the Go API + real PostgreSQL `:8099` | **74 passed, 0 failed** |

## End-to-end coverage (74 assertions)

- Health, five accounts (admin/owner/learner/other/stranger), tenant provisioning.
- Entitlement gate agrees with the server-authoritative module catalog; learning
  becomes available after the learning plan is assigned.
- Invitations: learner and second member accept and join the tenant.
- Authoring: draft create (`draft`), save with sections/lessons/blocks, read back
  with a stable lesson id.
- Publish: rejected without `confirm`, v1 then v2, timeline shows both versions,
  course status becomes `published`.
- Offerings: open cohort offering (active, 1 seat), paid offering, capacity update,
  list returns both.
- Enrollment: learner self-enrolls (201, `enrolled`), duplicate enroll rejected
  (409), paid offering returns `503 unavailable`, roster counts 1 enrolled,
  second member waitlists at position 1 and withdraws (`withdrawn`).
- Player: `my-learning` returns the enrollment, player loads the same lesson,
  outline has 1 lesson, progress starts at 0 %, save completes it to 100 %
  (`Completed`) and the player reflects it.
- Authorization: learner cannot author (403), a tenant member can read the course
  catalog (200), learner cannot revoke another learner (403).
- Archive: 204, then draft save on an archived course is rejected (409).
- Cross-tenant isolation: a member of another tenant gets 404 for the course and
  the player.

## Defects found and fixed during WP04 verification

- `ApplyEnrollmentTransition` refused a first-time `enroll` because an absent row
  was modelled as the empty state without an explicit case; a fresh enrollment
  now transitions to `enrolled`. Covered by
  `TestApplyEnrollmentTransition`.
- `users_tenant_member_read` was missing on migrated databases, so the learning
  `UserDirectory` could not resolve a member by email inside tenant scope and
  `learner_user_id` stayed NULL, breaking `my-learning` and the player. Restored
  by `000009`; the E2E now asserts the learner home and player.

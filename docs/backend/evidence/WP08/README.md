# WP08 evidence — live sessions (FR-16)

Date: 2026-12-06
Status: module implemented, migration applied to `dexotic_lms_dev` and
`dexotic_lms_test`, handler mounted in `apps/api/main.go`, and the end-to-end
script passes **92/92** against the real Go API, PostgreSQL and the WP03 media
worker. Vendor SFU/RTC, recording storage and CDN playback remain deferred to
G1 (ADR-003/ADR-005). G0–G5 remain unapproved. Every endpoint is
`x-provisional: true`.

The simulator run above is historical. See [T4.2 lobby consent](lobby-consent-checkpoint.md) for the current Go-backed lobby and its offering enrollment boundary, and [T4.3 attendance review](attendance-review-checkpoint.md) for the owner/admin read-only flow. Runtime media remains unavailable.

## Scope verified

- Session lifecycle `scheduled | live | closed | canceled` is derived
  server-side from `canceledAt`, `endedAt`, `startedAt`, `startAt`, `endAt` and
  the server clock. A client-supplied state is never trusted. A started session
  stays live until the host ends it; a past window without a start derives
  `closed`; cancellation wins over every other flag.
- Scheduling requires `owner|admin|branch_admin|instructor`. Start, end,
  recording publication and cancellation require the recorded host or one of the
  same staff roles. Moderation requires the host or one of the same staff roles.
- Capacity: `0` is an explicit unlimited setting. Joined rows are counted
  server-side inside a `SELECT … FOR UPDATE` transaction so two concurrent joins
  cannot oversubscribe a room.
- Join grants: random opaque token, stored only as a SHA-256 hash, scoped to
  tenant + session + user + role, TTL 15 minutes (provisional `Policy`), and
  single-use through `used_at IS NULL`. The provider room token is returned once
  and never persisted.
- Consent: participation consent is required before a join grant and before
  attendance; recording consent is additionally required when
  `recording_enabled` is true. Consent is an explicit per-kind record, not a
  client flag.
- Attendance: one row per `(session, participant, kind, UTC minute bucket)`;
  inserts use `ON CONFLICT DO NOTHING` and report `deduped`. Active minutes are
  counted by **user** over distinct buckets, so a heartbeat/reconnect storm
  cannot inflate attendance and the staff snapshot is keyed consistently.
- Moderation: append-only ledger for `mute|unmute|remove|restore|chat_disable|
  chat_enable`, a required non-empty reason, and a database trigger that rejects
  `UPDATE`/`DELETE`. `remove`/`restore` also change the participant state.
- Recording publication: only for a closed session, only by the host/staff, and
  only through the `RecordingSink` port. `live_recordings` stores the WP03
  `media_assets(id)` reference; the module never stores bytes or writes media
  tables.
- Replay: scoped, expiring (24 h provisional), hash-only grant issued only for a
  ready recording on a closed session and only to a member with participation
  consent.
- Entitlement: every read/write requires the tenant `learning` module through
  the existing gate; a missing resolver fails closed (`503`), a missing
  entitlement returns `403`.
- Tenant isolation: RLS on all eight WP08 tables under `dexotic_app`, indexed
  foreign keys, and a cross-tenant read/write probe in the integration suite.

## Migration

`db/migrations/000013_live.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -f` (exit 0 on both).

- 8 tables: `live_sessions`, `live_join_tokens`, `live_participants`,
  `live_consents`, `live_attendance_events`, `live_recordings`,
  `live_replay_tokens`, `live_moderation_actions`.
- Unique constraints: `live_participants(session_id, user_id)`,
  `live_consents(session_id, user_id, kind)`,
  `live_attendance_events(session_id, participant_id, kind, minute_bucket)`,
  `live_recordings(session_id)`, plus unique token hashes.
- 1 guard trigger: `live_moderation_actions_append_only`.
- 8 tenant RLS policies (`<table>_tenant_access`) and `dexotic_app` grants.
- Test database after `000001`–`000011` + `000013`: **73 tables** (`000012`
  commerce is merged separately). The WP08 slice contributes **8 live tables and
  8 live policies**.

## Composition-root wiring (lead-owned, applied)

- `liveAccessor`, `liveGate` and `liveRecordingSink` live in `apps/api/main.go`
  next to the other module adapters. No SQL is written in the composition root.
- `liveRecordingSink` calls `mediaSvc.Statuses` and rejects an asset that is
  absent from the tenant (`404`) or not `ready` (`503`), so a foreign asset id
  cannot be attached even though RLS does not cover the plain FK reference.
- The RTC provider is `liveRtc.NewStub()` **only outside production**. A
  production deployment leaves it nil and every provider-dependent use case
  fails closed with `503` until G1 selects a vendor.
- `liveHandler.TenantRoutes(p)` is mounted on the authenticated tenant group,
  after the assessment and engagement handlers.

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test -count=1 ./internal/live/...` | EXIT 0 — `domain` and `transport/http` ok |
| `go test -count=1 -race ./internal/live/...` | EXIT 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_test?host=/tmp&sslmode=disable go test -count=1 -tags=integration -race ./internal/live/infrastructure/postgres_test/` | EXIT 0 — `ok … 1.106s` (`TestLiveRepositoriesRoundTrip`, `TestLiveRLSTenantIsolationAndDedupe`) |
| `psql -d dexotic_lms_dev -v ON_ERROR_STOP=1 -f db/migrations/000013_live.sql` | EXIT 0 |
| `psql -d dexotic_lms_test -v ON_ERROR_STOP=1 -f db/migrations/000013_live.sql` | EXIT 0 |
| `node tools/guard-backend.mjs` | EXIT 0 — `backend guard: OK` |
| `npm run baseline:check` | EXIT 0 — `baseline: OK — 8 specifications unchanged` |
| OpenAPI merge | `contracts/openapi/v1.yaml` at `0.0.8-wp08-provisional`: 106 paths, 190 schemas, 2 parameters; 11 live paths added, all 13 operations `x-provisional: true` |
| `bash docs/backend/evidence/WP08/wp08-e2e.sh` | EXIT 0 — **92 passed, 0 failed** |

## Defect found and fixed by the live E2E

`AttendanceRepo.MinutesByParticipant` grouped by `participant_id` while the
staff snapshot serializes the map as `userId`. The first learner therefore
always showed `minutes=0` even though the row existed. The aggregate now groups
by `user_id`, and both integration tests assert `minutes[participant.UserID]`.
Re-run after the fix: 92/92.

## Test coverage

- Unit (`internal/live/domain/live_test.go`): state derivation (all precedence
  rules), capacity (`0` = unlimited, full rejects), join/replay token
  scope+expiry+single-use, consent kinds and recording-consent requirement,
  moderation policy and reason validation, attendance minute bucketing, schedule
  normalization and start/end/record transitions.
- Transport (`internal/live/transport/http/handler_test.go`, `httptest`): the
  real application service with in-memory repositories, a fake transactor, a
  fixed clock and the deterministic RTC stub. Covers role denial, consent gate
  (participation then recording), join grant, learner start denial, host start,
  attendance dedupe, host-only moderation (missing-reason 400), removal blocking
  self-rejoin until the host restores the participant, staff vs learner detail
  surface, end, recording attach through the sink, replay grant and provider
  fail-closed (`503`).
- Integration + race (`internal/live/infrastructure/postgres_test/rls_test.go`,
  build tag `integration`): RLS returns zero rows for a foreign tenant across
  all eight tables, a cross-tenant session read is not found, a cross-tenant
  insert is rejected by `WITH CHECK`, attendance dedupes within one minute, a
  join token is single-use, and the moderation trigger rejects `UPDATE`.
- Integration round-trip (`.../repo_roundtrip_test.go`): every repository method
  runs against the real schema as `dexotic_app` — session create/read/lock/list/
  update, consent upsert/replace/read, participant upsert/count/list/LeftAll,
  attendance insert/dedupe/recent/minutes, recording upsert/read, replay insert,
  and moderation insert/list including a nullable target.

## End-to-end flow (executed)

`docs/backend/evidence/WP08/wp08-e2e.sh` requires the API, PostgreSQL and the
WP03 media worker. It exercises:

1. Health, seven accounts, tenant provision, `learning` entitlement.
2. WP03 upload of a 1×1 PNG until the asset is `ready`.
3. Invite and accept three learners.
4. Schedule validation and role denial.
5. Consent gate (participation then recording) before the join grant.
6. Host start → `live`; learner start denied.
7. Attendance join/heartbeat dedupe, capacity release and re-admit.
8. Staff attendance snapshot; learner snapshot `403`.
9. Moderation append with a required reason.
10. Host end → `closed`; attendance after close `409`.
11. Host recording attach → `ready` with the WP03 asset id.
12. Replay grant for a member; non-member denied.
13. Cancel a scheduled session → `canceled`, then start `409`.
14. Cross-tenant detail/join/start denial.

## Out of scope / deferred (G1)

- Real SFU/RTC vendor, provider room policies and production join-token format.
- Recording capture/transcode storage and CDN playback. `RecordingSink` is the
  only bridge to WP03; no media bytes or media-table writes live here.
- Plan-based live capacity, recording retention and replay TTL overrides. The
  provisional `JoinTokenTTL=15m` and `ReplayTokenTTL=24h` are operational
  safety limits, not tenant/plan entitlements.
- Live chat, whiteboard, breakout rooms, polls and transcripts.

## Known blockers

- **Provider selection (G1):** no RTC vendor is selected. Production wiring
  leaves the provider nil and fails closed; the deterministic stub is used only
  outside production and is documented as local/demo behaviour.
- **Recording sink:** the adapter validates tenant ownership and readiness but
  does not transcode or copy bytes; recording storage remains WP03's job.
- **Live media path:** replay returns a scoped grant, not a signed CDN URL,
  because no playback provider is approved.

## Files

- `db/migrations/000013_live.sql`
- `internal/live/**`
- `contracts/openapi/v1.yaml` (WP08 increment)
- `apps/api/main.go` (composition-root wiring)
- `docs/backend/contracts/wp08.openapi.yaml`
- `docs/backend/evidence/WP08/wp08-e2e.sh`
- `docs/backend/evidence/WP08/README.md`

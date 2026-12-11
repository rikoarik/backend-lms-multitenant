# WP16 ops runbook (draft for ops-reviewer approval, G3)

Scope: dev/prod parity notes for the Go monolith (`apps/api`, `apps/worker`)
+ PostgreSQL. All commands use the dev conventions from the module READMEs
(`LMS_API_ADDR`, `LMS_DATABASE_URL` on `/tmp` socket). No approval claimed.

## 1. Health and alert signals

- Liveness: `GET /healthz` → `{"data":{"status":"ok","version":"…"}}`.
  Every API envelope also carries `correlationId` (body) and
  `X-Correlation-ID` (header); alert if the header is absent — it means the
  shared `httpapi` writer was bypassed (verified present in NFR-14 probe).
- **`/healthz` is liveness only.** The handler returns a static payload and does
  not touch PostgreSQL, the outbox or any provider, so a `200` here does **not**
  mean the backend can serve requests. There is no readiness endpoint yet; until
  one exists, verify readiness with a real authenticated read
  (`GET /tenants/<slug>/modules`) and the outbox query below.
- Worker liveness: the daemon probe `GET :8090/healthz` (set
  `LMS_WORKER_HEALTH_ADDR=:8090`; `vercel.json` `livenessProbe` uses it) and the
  startup line `worker ready env=… version=…`. The probe reports process
  liveness only. **The outbox relay is fail-closed today**: it logs
  `outbox dispatch unavailable; pending events will be retained` and changes no
  rows until a dispatcher is configured, so `published_at` never advances and a
  growing `published_at IS NULL` count is expected, not a stuck relay.
- DB: alert on connection-pool saturation, `webhook_deliveries` error rate, and
  settlement/reconciliation mismatch (see §4).

## 2. Restart order (OPS-03)

1. Stop traffic at the edge (reverse proxy), keep DB running.
2. `apps/worker`: SIGTERM (drain via `signal.NotifyContext`), then start.
   Rationale (WP08 lesson): **the worker must be running before replaying
   live-session flows** — recording finalization is async; the first WP08
   regression scored 86/6 without the worker and 92/92 with it. WP16 keeps
   the worker running for the whole run (`docs/backend/evidence/WP16/`).
3. `apps/api`: SIGTERM, then start with the same `LMS_API_ADDR`,
   `LMS_PLATFORM_ADMIN_EMAILS`, `LMS_DATABASE_URL`.
4. Verify: `/healthz` ok → run `docs/backend/evidence/WP16/wp16-e2e.sh`
   (220 checks, ~2 min) as the smoke test before re-opening traffic.

**Deployment target (declared, NOT verified):** `vercel.json` now declares the
worker as a Vercel Daemon (`backend/Dockerfile.worker`, one `iad1` instance,
liveness probe `:8090/healthz`). Daemons are long-running and production-only
during the beta. This closes the earlier "no worker target" gap in config, but
the daemon image, probe and rollout have **not** been built or observed on
Vercel (no container runtime or project credentials on the development host).
See `vercel-services-target.md`. `Dockerfile.vercel` still does not copy
`db/migrations` and no code calls `internal/shared/migrate`, so a fresh
database still needs a separate, owner-approved migration job (BE00-R02/R04).

## 3. Outbox retry and dead-letter posture (KNOWN GAP)

The relay in `internal/shared/outbox/relay.go` is **fail-closed**: without a
configured dispatcher it logs once and retains every pending event; it does not
claim, dispatch, or stamp `published_at`. There is **no dispatcher, no retry
counter, no dead-letter table, and no poison-event quarantine yet**. Required
before pilot (tracked as a G3 finding and BE00-R05, not a waiver):

- add `attempts`, `next_retry_at`, `last_error` to `outbox`;
- move events past the retry budget to a `dead_letter` table with the same
  `event_id`/`tenant_id`/`correlation_id` for operator replay;
- `consumer_inbox` (WP15) already dedupes inbound automation events —
  mirror that idempotency key discipline on every new consumer.

Manual recovery today: inspect pending events with
`SELECT * FROM outbox WHERE published_at IS NULL ORDER BY occurred_at`.
They are retained, not retried — there is no claim or dispatch loop to restart
until a dispatcher is configured. Do not report these events as delivered.
Replay is safe for commerce: the local-stub webhook handler is idempotent
(`duplicate:true`, exactly one settlement row after 5 replays — NFR-07).

## 4. Reconciliation (daily, PAY)

- `webhook_deliveries` (3 rows dev) vs `settlements` (16 rows dev):
  every `payment.succeeded` intent must resolve to exactly one settlement
  row; the NFR-07 probe asserts `sale=total, rows=1, balance=total`.
- Provider reconciliation report per testing-guide PAY-01–09 is NOT_RUN
  (local-stub only; EXT-02 sandbox pending) — do not present the stub
  ledger as provider reconciliation.

## 5. Log redaction and audit correlation (NFR-14)

- `httpapi.go:3` — envelopes never carry PII, tokens, prompts, or payment
  credentials; the relay logs `eventType/aggregateId/tenantScoped` only.
- Every privileged/billing/grade/support/module action must keep
  tenant/scope, actor, action, time, correlation ID. The NFR-14 probe
  asserts tenant-role denial on platform routes and correlation echo in
  body + header. Full per-action field matrix: NOT_RUN (see `nfr/README.md`).
- Support internal notes are hidden from the requester (J14 asserts the
  note text is absent from the learner-visible ticket).

## 6. Incident tabletops (documented, no live drill run)

All four are paper exercises against the current implementation; no
simulated incident touched real customers. Next step in each case is a
controlled drill with owner approval.

### T1 — tenant data leak (cross-tenant read suspected)

1. Freeze: revoke suspect tokens, snapshot `platform_audit` + `outbox`
   around the correlation IDs. 2. Scope: re-run `nfr-nfr01-nfr07.sh`
   SEC-01 matrix; every 200-with-foreign-data is an S0. 3. Evidence:
   preserve `platform_audit` rows (actor/tenant/action/time/correlation),
   RLS policies are defense-in-depth — the app check is authoritative.
   4. Notify per approved breach plan (EXT-01, G4). Current posture:
   27/27 denied on the matrix; no S0 open in executed suites.

### T2 — payment outage / double-charge scare

1. Freeze payouts; keep the webhook endpoint up (idempotent replays are
   safe). 2. Reconcile `webhook_deliveries` × `settlements` per §4; exactly
   one row per intent is the invariant (NFR-07 measured). 3. If a provider
   outage blocks callbacks, orders stay in the pre-paid state — access is
   granted only on verified `payment.succeeded` (J06 unpaid-player denial).
   4. Refund path revokes paid access (J06 measured). Sandbox
   reconciliation (EXT-02) still required before real money.

### T3 — AI incident (unsafe output / suspected leakage)

1. Disable at the policy switch (`PUT …/ai/policy {"enabled":false}` —
   fail-closed, J09-pattern), preserving `ai_usage_events` rows
   (`correlation_id`, tokens, status) for review. 2. Check the test corpus
   for cross-tenant leakage (NFR-08 benchmark NOT_RUN — do not claim
   containment beyond the policy switch + RLS scoping). 3. Vendor/contract
   posture is EXT-03 (G4); only `stub-model` exists in dev.

### T4 — RTC failure mid-exam-adjacent live class

1. Session state is server-side (`start/end`, attendance heartbeats with
   `deduped:true`); a dropped client re-joins with a fresh grant after
   consent recheck (J07). 2. Recording finalization needs the worker —
   restart order §2 applies. 3. Heartbeat dedupe keeps attendance exact
   under reconnect storms (measured). Real RTC capacity (NFR-10) NOT_RUN.

## 7. Backup and point-in-time recovery (OPS-01)

Run the [local PostgreSQL PITR rehearsal](ops01-pitr.sh) with PostgreSQL 18
client and server binaries first on `PATH`, plus Go, Bash, Python 3, curl, jq and
FFmpeg. It builds fresh API and worker binaries, applies all migrations to a
private cluster, seeds it via the WP16 journeys, verifies a base backup and
restores archived WAL to a named point. Application and RLS checks run on the
recovered cluster. For recovery evidence alone, leave `WP16_K6_BIN` unset.
When k6 is enabled, the command also reports the load test exit status.
[Run evidence](production-readiness-follow-up.md)

The drill refuses to run on a dirty working tree (`WP16_PITR_ALLOW_DIRTY=1` to
override), keeps its diagnostics on success (`WP16_PITR_CLEANUP=1` to remove),
and writes `summary.txt` with the commit, restore-point LSN, both timings and the
table fingerprints. `bash check-evidence.sh` re-checks the manifest hashes.

For G3, repeat the timed drill with the staging backup service, authorized
representative data, the deployed API and worker, and the approved backup
retention and encryption configuration. Record the last recoverable durable
event and elapsed time through service verification against RPO ≤1h and RTO
≤4h. Verify media recovery separately under testing-guide §11.

### What the local drill does and does not prove

Proven locally: the base backup verifies (`pg_verifybackup`), archived WAL replays
to a named restore point, a row written after the base backup but before the
target is present after recovery, a row written after the target is absent, six
tenant/commerce tables match the source by md5, and the recovered cluster serves
authenticated reads with deny-by-default RLS.

Not proven: the 473 ms / 1767 ms figures are **drill measurements, not RPO/RTO**.
The first is the data-loss window the script chose (restore point → simulated
stop); the second runs from the simulated stop through the service checks and
excludes detection, DNS/edge cut-over and any transfer from a backup service.
Production RPO is bounded by `archive_timeout`, which must be set on every
production cluster — the drill now sets it to 60 s, but no production config in
this repo sets it. Also unproven locally: the full ~140-table schema (only six
tables are fingerprinted), `schema_migrations` bookkeeping (migrations are applied
with `psql -f`, not `internal/shared/migrate`), worker/outbox recovery (the worker
is never started on the recovered cluster), and media objects (only PostgreSQL is
backed up). The drill keeps its diagnostics now; `summary.txt` records the commit,
the restore-point LSN and both timings, and `check-evidence.sh` guards the
manifest hashes.

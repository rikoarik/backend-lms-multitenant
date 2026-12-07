# WP16 NFR registry — measured values vs NOT_RUN

Date: 2026-12-07. Environment: API `go run ./apps/api` on `:8099`, worker
`go run ./apps/worker`, PostgreSQL dev on `/tmp` socket
(`dexotic_lms_dev`, 21 MB, 140 tables), macOS arm64, localhost.
IDs mirror `testing-guide.md` §9 (`PERF-NFR-xx`, shortened to NFR-xx below).
No gate (G3) is claimed; thresholds are PRD targets to record against.

The [production-readiness follow-up](../production-readiness-follow-up.md)
records later local measurements for NFR-03/04, NFR-05 and NFR-13. The table
below is the original run registry.

| ID | PRD target (short) | WP16 status | Evidence |
|---|---|---|---|
| NFR-01 | 0 unauthorized reads/writes | **MEASURED — 27/27 denied** | `nfr-nfr01-nfr07.sh` (SEC-01–09 matrix, 2 tenants + stranger); raw log `/tmp/wp16_nfr0107b.log` |
| NFR-02 | 99.5% monthly availability | **NOT_RUN** — needs ≥30d synthetic probes; single-day localhost run cannot evidence a monthly ratio. Next: 1-min login+read heartbeat to staging, monthly eligible/total probe ratio with exclusions doc | — |
| NFR-03 | p95 ≤500ms reads / ≤1s writes (pilot load) | **MEASURED (localhost, empty-tenant baseline, NOT pilot load)** — 30 samples × 8 endpoints: all p95 ≤ 7ms (table below). Passes the numeric bar on localhost but the *stated pilot load* half (20 tenants/10k memberships/k6 mix per §9) is NOT_RUN; needs seeded dataset + k6 run. No `k6` binary on this host | `nfr-nfr03.sh`, raw CSV `nfr/nfr03-latency-20261207T020301Z.csv`, summary `/tmp/wp16_nfr03.log` |
| NFR-04 | 500 sessions / 200 exam / 5×50 live | **NOT_RUN** — no `k6` binary on host, no RTC client harness, no seeded 10k-membership dataset. Next: build §9 mixed-load fixture, run k6 HTTP + RTC tools ×3 reps | — |
| NFR-05 | RPO ≤1h, RTO ≤4h | **PARTIAL — drill lokal dieksekusi; pilot/staging NOT_RUN** | `ops01-pitr.sh` menjalankan base backup + replay WAL ke restore point bernama, lalu memverifikasi isi 6 tabel, sign-in, deny lintas tenant, dan RLS deny-by-default. Angka waktunya ukuran drill, bukan RPO/RTO produksi (lihat `production-readiness-follow-up.md` §Reproduksi lokal dan `ops-runbook.md` §7). Masih NOT_RUN: layanan backup, retensi, enkripsi, dataset representatif, worker/outbox, media. |
| NFR-06 | no duplicate attempts/grades | **MEASURED (subset)** — J05 resubmit-after-submit → `409`; J07 double heartbeat → `deduped:true`; exactly-one ledger row after 5 webhook replays (NFR-07 section). Full EXAM-01–06 crash/reconnect matrix is NOT_RUN (needs kill-mid-attempt harness) | `wp16-e2e.sh` J05/J07, `nfr-nfr01-nfr07.sh` NFR-07 |
| NFR-07 | zero duplicate entitlement/ledger on replay | **MEASURED — 5 identical `payment.succeeded` deliveries → 1 settlement row** (`sale=100000 rows=1 balance=100000`), replays 2–5 flagged `duplicate:true`, tenant-B ledger untouched | `nfr-nfr01-nfr07.sh`, raw log |
| NFR-08 | ≥90% grounded / ≥95% uncertainty / 0 leakage | **NOT_RUN** — AI provider is `stub-model` only; no reviewed benchmark corpus exists. Next: build answerable/unanswerable sets, run AI-01–08, independent review | — |
| NFR-09 | p95 first text ≤5s, timeout/retry/cancel | **NOT_RUN** — same stub-model reason; no approved provider wired. Next: approved-provider pilot workload, first-text percentile + cancel/timeout evidence | — |
| NFR-10 | 5×50 rooms, ≥98% joins, p95 join ≤8s | **NOT_RUN** — no RTC workload harness; no real provider path in dev. Session/consent/attendance/replay state machine IS covered (J07). Next: LIVE-05 with RTC clients + recording verification | — |
| NFR-11 | WCAG 2.2 AA key journeys | **NOT_RUN** — web E2E is lead-owned FE scope; no axe/manual screen-reader run from this harness. Next: A11Y-01–03 suite on staging | — |
| NFR-12 | crash-free ≥99.5%, tenant-switch purge | **NOT_RUN** — no pilot telemetry, no device runs. Server-side analogue measured: cross-tenant reads denied after switch (SEC matrix). Next: MOB suite + ≥1000-session telemetry | — |
| NFR-13 | no open critical/high; isolation/payment critical never waived | **MEASURED (harness scope)** — `go vet ./...` clean (see verification); `govulncheck` NOT installed — dependency scan NOT_RUN. Open findings: none in executed suites. Independent review: NOT done (requires security/ops reviewer, G3) | verification log §5 |
| NFR-14 | privileged events carry tenant/scope/actor/action/time/correlation; secrets excluded | **MEASURED (subset)** — tenant-owned platform reads denied (403); `X-Correlation-ID` request echoed in body AND response header; J14 internal note hidden from requester; no secrets in bodies (grep check in runbook). Full per-action audit-field matrix is NOT_RUN | `nfr-nfr01-nfr07.sh` NFR-14 |

## NFR-03 measured table (localhost baseline, 2026-12-07)

| endpoint | n | p50 (s) | p95 (s) | max (s) |
|---|---|---|---|---|
| auth-me | 30 | 0.002 | 0.002 | 0.004 |
| create-course | 30 | 0.004 | 0.006 | 0.006 |
| healthz | 30 | 0.000 | 0.000 | 0.000 |
| learning-calendar | 30 | 0.005 | 0.007 | 0.011 |
| learning-courses-list | 30 | 0.005 | 0.006 | 0.031 |
| my-learning | 30 | 0.003 | 0.004 | 0.004 |
| report-catalog | 30 | 0.004 | 0.007 | 0.010 |
| tenant-modules | 30 | 0.003 | 0.005 | 0.006 |

Method: sequential `curl %{time_total}`, server end-to-end on localhost.
Excludes: pilot-load mix, think time, cache cold/warm split, DB at scale.
Raw: `nfr/nfr03-latency-20261207T020301Z.csv`.

## Metered-usage tables behind the cost model (dev counts 2026-12-07)

`ai_usage_events` 12 rows (556 tokens total; features tutor/question_draft/
course_draft × stub-model); `media_assets` 9 rows (`size_bytes` meter);
`live_attendance_events` 34 rows; `settlements` 16 rows; `webhook_deliveries`
3 rows; `platform_audit` 295 rows; DB total 21 MB. Cost model in
`cost-model.md` reads only these tables — no invented unit prices.

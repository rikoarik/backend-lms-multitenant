# WP16 evidence — release readiness (regression + measured NFR + ops)

Date: 2026-12-07. Status: cross-module regression J01–J14 green against the
real Go API + real PostgreSQL; NFR measured where the harness can measure,
NOT_RUN with reason and next step where it cannot. **No gate (G2–G5) is
approved, no legal/vendor/store claim is made.** Every WP16 endpoint used is
an existing provisional module route; nothing was wired in
`apps/api/main.go`, the OpenAPI contract is untouched, and no migration
`000019` was needed (no new business tables).

See [production-readiness follow-up](production-readiness-follow-up.md) for later
checks against a fresh PostgreSQL cluster, recovery and HTTP load measurements,
the Go security update, and the current production blockers. The results below
describe the original run.

## How to rerun (lead)

```bash
# 1. API + worker (keep the worker running — WP08 recording needs it)
LMS_API_ADDR=:8099 LMS_PLATFORM_ADMIN_EMAILS=<admin> go run ./apps/api
LMS_DATABASE_URL=<dev-url> LMS_PLATFORM_ADMIN_EMAILS=<admin> go run ./apps/worker

# 2. regression (220 checks, ~2 min)
./docs/backend/evidence/WP16/wp16-e2e.sh

# 3. NFR probes
./docs/backend/evidence/WP16/nfr-nfr03.sh        # latency samples + CSV
./docs/backend/evidence/WP16/nfr-nfr01-nfr07.sh  # zero-unauth matrix + replay ledger + audit
```

## Files

| File | What |
|---|---|
| `wp16-e2e.sh` | J01–J14 regression, 220 checks: positive paths + cross-tenant / revoked / expired / duplicate negatives per journey |
| `nfr-nfr03.sh` | NFR-03 latency probe (8 endpoints × 30 samples → raw CSV in `nfr/`) |
| `nfr-nfr01-nfr07.sh` | NFR-01 zero-unauth matrix (27 probes), NFR-07 5× replay ledger, NFR-14 audit/correlation |
| `nfr/README.md` | NFR-01–14 registry: measured values vs NOT_RUN with next steps |
| `ops-runbook.md` | health/alert, restart order (OPS-03), outbox/DLQ gap, redaction, reconciliation, tabletops T1–T4 |
| `cost-model.md` | variable-cost-per-tenant structure from metered tables (no invented prices) |
| `manifest.json` / `results.json` | testing-guide §12 evidence (run id, SHAs, per-journey and per-NFR status) |

## Results (2026-12-07, raw logs under `/tmp/wp16_run*.log`)

- Regression: **220/220 PASS**, 4 consecutive green runs (incl. post-fix rerun).
- NFR-01: 27/27 denied. NFR-03: p95 ≤ 7 ms localhost baseline (pilot-load half NOT_RUN).
- NFR-06 subset, NFR-07, NFR-14 subset: PASS (see `results.json`).
- NFR-02/04/05/08/09/10/11/12: NOT_RUN with executable next step each.
- NFR-13: `go vet` clean, 0 open findings in executed suites; `govulncheck` absent (dep scan NOT_RUN), independent review NOT done.
- Known gap (tracked, not waived): outbox relay has no retry counter / dead-letter table — see runbook §3.

## Contract impact

None. No `contracts/openapi/v1.yaml` change, no `main.go` wiring change,
no DB migration, no new dependency. Changed files are all under
`docs/backend/evidence/WP16/` (new evidence scripts + docs).

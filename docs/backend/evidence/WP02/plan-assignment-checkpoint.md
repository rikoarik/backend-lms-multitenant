# WP02 effective plans and reassignment

Current isolated evidence, separate from the historical PostgreSQL and HTTP E2E results in this directory. No gate approval or migration execution.

- Public pricing lists the highest effective published version of each plan key. Platform assignment rejects a version that is not effective.
- Existing subscriptions preserve status, trial start/end, billing period and scheduled cancellation when switching plans. A same-version retry writes no subscription, change log, audit record or outbox event. The existing first-assignment trial behavior is unchanged.
- The PostgreSQL adapter takes a tenant assignment lock before reading or creating the subscription. The unit test checks application call ordering, not lock contention or rollback on PostgreSQL.
- Passed: `go test ./backend/internal/entitlements/...`, `go test -race ./backend/internal/entitlements/...`, and `go vet ./...`. The integration-tagged suite compiled without a database. The effective-date seed in `wp02-e2e.sh` was updated; the script was not rerun.

Open: database concurrency and RLS verification; provisioning-time eligibility and trial policy; payment provider, merchant of record, invoices, tax, dunning, proration and usage ledger. The provisional assignment contract describes only current behavior.

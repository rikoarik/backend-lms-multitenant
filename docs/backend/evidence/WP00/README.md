# WP00 outbox relay evidence

Status: in progress. No gate approval is implied.

The relay storage adapter claims events using transactionally assigned leases, preserves ordering behind earlier unpublished aggregate versions, and prevents stale leases from acknowledging or failing a newer attempt. A configured retry policy provides bounded attempts with exponential backoff and jitter. Failed or repeatedly abandoned events are marked dead-lettered; a dead-lettered earlier version blocks later versions of the same aggregate. Only fixed error categories are persisted, not publisher error text.

The relay provides at-least-once delivery: a publisher can accept an event and the acknowledgement can fail, so a retry can publish the same event ID again. A real publisher must acknowledge only after durable acceptance, and consumers must deduplicate by event ID and enforce their own authorization before delivering protected data. The ordering check observes committed events and depends on producers serializing aggregate version changes.

`go test -race -tags=integration -count=1 ./internal/shared/outbox/...` passed using isolated PostgreSQL through migration 000031 and a non-owner NOBYPASSRLS worker role granted only the relay functions. Tests exercised aggregate ordering, concurrent claims, stale leases, retry/dead-letter transitions, crash recovery, malformed envelopes, and repeated delivery after an acknowledgement failure. The integration test creates a separate database and role, so its isolated test account needs CREATEDB and CREATEROLE; never point it at production. Function owners in the test are migration owners, not reviewed production roles.

The full `go test -race -tags=integration -count=1 ./...` suite, `go build ./...`, `go vet ./...` and the backend guard passed on temporary PostgreSQL through 000031. A separate synthetic upgrade from 000030 preserved one pending and one published event and allowed the pending event to be claimed; this is not a representative-data migration or restore test.

The relay is not wired into `apps/worker`: there is no configured publisher, consumer, retry policy, worker role, or event registry. Durable consumer inbox/deduplication, authorized dead-letter replay, telemetry, retention, operational recovery, representative-data migration testing, and production role/function-owner review remain open. Do not mark events delivered using a no-op publisher or treat these tests as release evidence.

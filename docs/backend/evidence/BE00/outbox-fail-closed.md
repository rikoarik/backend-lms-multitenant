# Outbox dispatch safety follow-up

The existing relay logged pending events and set `published_at` despite having no downstream consumer. This could permanently hide undelivered events. The relay now leaves all events pending and reports that its dispatcher is unavailable. The worker continues its media loop and reports the missing dispatcher once at startup.

Verification: `go test ./internal/shared/outbox ./apps/worker` and `go vet ./internal/shared/outbox ./apps/worker` exited 0. Unit tests cover fail-closed dispatch and cancellation; no PostgreSQL integration test was run for this change.

This is containment, not outbox delivery. A durable dispatcher, consumer acknowledgements, retry semantics, and least-privilege separation for producers and relay remain outstanding. Historical events already marked published are not modified; any recovery requires an environment-specific investigation. The existing permissive outbox policy is not fixed by this code change.

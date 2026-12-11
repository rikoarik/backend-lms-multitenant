# Learning progress safety checkpoint

Scope: independent WP04 hardening. Progress writes reject canceled offerings, and progress and offering updates now lock the same offering row before checking or changing its status. Enrollment lookup failures other than not-found propagate instead of being presented as absent enrollment. The progress upsert preserves an existing completed state when an older concurrent write conflicts.

Verification: `go test -race ./internal/learning/...` passed after the offering-update lock change. Unit tests use repository doubles and check the SQL shape, not database semantics. Concurrent PostgreSQL cancellation/progress and competing progress transactions remain NOT_RUN. The exclusive offering lock serializes progress writes for all learners on the offering; contention and a narrower safe locking strategy require measurement. These changes do not establish prerequisite enforcement, enrollment revocation race safety, or WP04 completion.

No API contract or frontend interface changed. No database or historical migration was modified.

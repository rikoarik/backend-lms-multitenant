-- An opaque session credential must identify at most one session.
-- Reconcile duplicate hashes before applying.
CREATE UNIQUE INDEX sessions_refresh_token_hash_key ON sessions (refresh_token_hash);

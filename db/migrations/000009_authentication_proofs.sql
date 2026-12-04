-- Written only by the trusted authentication adapter after required checks pass.
CREATE TABLE authentication_proofs (
  proof_hash text PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE authentication_proofs ENABLE ROW LEVEL SECURITY;

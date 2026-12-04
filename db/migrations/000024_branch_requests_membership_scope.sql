-- An idempotency record must belong to a real membership in its tenant. A
-- membership removal clears only that membership's retry snapshots; global
-- identity, audit and other tenants are not deleted by this foreign key.
-- Reconcile any existing orphan records before applying this constraint.
ALTER TABLE branch_creation_requests
  ADD CONSTRAINT branch_creation_requests_membership_fk
  FOREIGN KEY (tenant_id, actor_id) REFERENCES memberships (tenant_id, user_id)
  ON DELETE CASCADE;

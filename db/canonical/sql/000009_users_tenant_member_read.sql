-- +goose Up
-- +goose StatementBegin
-- WP04 follow-up: tenant members may read the profile rows of their fellow
-- members.
--
-- 000004 introduced `users_tenant_member_read`, but the policy was missing on
-- databases migrated before that statement landed in the file. Learning needs
-- it to resolve a learner by email/id inside a tenant-scoped transaction
-- without falling back to platform scope. Recreating it is idempotent and
-- keeps fresh installs (where 000004 already creates it) identical.

DROP POLICY IF EXISTS users_tenant_member_read ON users;
CREATE POLICY users_tenant_member_read ON users FOR SELECT
  USING (id IN (
    SELECT m.user_id FROM memberships m
    WHERE m.tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  ));

-- +goose StatementEnd

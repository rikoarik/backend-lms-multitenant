-- +goose Up
-- +goose StatementBegin
-- 000005_branches_platform_write — forward fix.
--
-- 000004 introduced the platform-scoped provisioning path, which creates the
-- first branch in the same transaction that creates the tenant. The
-- branches_platform_write policy was added to 000004 after that migration had
-- already been applied to the local dev/test databases, so it was missing live.
-- Re-applying it forward keeps applied migrations append-only and makes a
-- fresh database reach the same final state.

DROP POLICY IF EXISTS branches_platform_write ON branches;
CREATE POLICY branches_platform_write ON branches FOR INSERT
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

-- +goose StatementEnd

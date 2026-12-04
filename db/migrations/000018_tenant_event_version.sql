-- Provisioning emits tenant aggregate version 1. Lifecycle transitions advance
-- it under the tenant row lock; all future tenant event producers must do so too.
ALTER TABLE tenants ADD COLUMN aggregate_version bigint NOT NULL DEFAULT 1 CHECK (aggregate_version > 0);

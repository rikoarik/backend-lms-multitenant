-- +goose Up
-- +goose StatementBegin
-- The runtime produces events in the source transaction; there is no configured dispatcher.
DROP POLICY outbox_app_access ON public.outbox;

REVOKE ALL PRIVILEGES ON TABLE public.outbox FROM PUBLIC, dexotic_app;
GRANT INSERT (
  event_id, event_type, schema_version, tenant_id, aggregate_id, aggregate_version,
  occurred_at, actor_ref, correlation_id, payload
) ON TABLE public.outbox TO dexotic_app;

CREATE POLICY outbox_tenant_producer ON public.outbox FOR INSERT TO dexotic_app
  WITH CHECK (
    current_setting('app.platform', true) IS DISTINCT FROM '1'
    AND tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND event_type IN (
      'member.invited', 'member.joined', 'tenant.module.changed',
      'tenant.branding.updated', 'tenant.domain.changed'
    )
  );

-- Both platform producers use the target tenant ID as their aggregate ID.
CREATE POLICY outbox_platform_producer ON public.outbox FOR INSERT TO dexotic_app
  WITH CHECK (
    current_setting('app.platform', true) = '1'
    AND nullif(current_setting('app.tenant_id', true), '') IS NULL
    AND tenant_id IS NOT NULL
    AND aggregate_id = tenant_id::text
    AND event_type IN ('tenant.provisioned', 'tenant.subscription.assigned')
  );
-- +goose StatementEnd

-- Run as the harness migrator against a disposable database at canonical version 31 or later.
-- Privilege probes use SET LOCAL ROLE, like a request transaction; fixtures roll back.
BEGIN;

DO $$
DECLARE
    col name;
    producer_columns CONSTANT name[] := ARRAY[
        'event_id', 'event_type', 'schema_version', 'tenant_id', 'aggregate_id', 'aggregate_version',
        'occurred_at', 'actor_ref', 'correlation_id', 'payload'
    ];
BEGIN
    IF NOT (SELECT relrowsecurity FROM pg_class WHERE oid = 'public.outbox'::regclass) THEN
        RAISE EXCEPTION 'outbox RLS is not enabled';
    END IF;

    IF has_table_privilege('dexotic_app', 'public.outbox', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
       OR has_any_column_privilege('dexotic_app', 'public.outbox', 'SELECT,UPDATE,REFERENCES') THEN
        RAISE EXCEPTION 'dexotic_app has outbox privileges beyond column-level INSERT';
    END IF;

    FOR col IN SELECT attname FROM pg_attribute
               WHERE attrelid = 'public.outbox'::regclass AND attnum > 0 AND NOT attisdropped
    LOOP
        IF has_column_privilege('dexotic_app', 'public.outbox', col, 'INSERT') <> (col = ANY(producer_columns))
           OR has_column_privilege('dexotic_app', 'public.outbox', col, 'INSERT WITH GRANT OPTION') THEN
            RAISE EXCEPTION 'unexpected dexotic_app INSERT privileges on outbox.%', col;
        END IF;
    END LOOP;
END $$;

SET LOCAL ROLE dexotic_app;

DO $$
DECLARE

    tenant_a CONSTANT uuid := 'e0000000-0000-0000-0000-000000000001';
    tenant_b CONSTANT uuid := 'e0000000-0000-0000-0000-000000000002';
    actor CONSTANT text := 'e1000000-0000-0000-0000-000000000001';
    probe CONSTANT uuid := 'e2000000-0000-0000-0000-000000000001';
    fixture_ref CONSTANT text := 'be00-outbox-producer';
    test_case record;
    statement text;
BEGIN
    PERFORM set_config('app.actor_id', actor, true);

    FOR test_case IN
        SELECT * FROM (VALUES
            ('invitation', '', tenant_a::text, tenant_a, 'member.invited', actor, true),
            ('membership', '', tenant_a::text, tenant_a, 'member.joined', actor, true),
            ('module', '', tenant_a::text, tenant_a, 'tenant.module.changed', tenant_a::text, true),
            ('branding', '', tenant_a::text, tenant_a, 'tenant.branding.updated', tenant_a::text, true),
            ('domain', '', tenant_a::text, tenant_a, 'tenant.domain.changed', actor, true),
            ('second tenant', '', tenant_b::text, tenant_b, 'member.invited', actor, true),
            ('provisioning', '1', '', tenant_a, 'tenant.provisioned', tenant_a::text, true),
            ('subscription', '1', '', tenant_b, 'tenant.subscription.assigned', tenant_b::text, true),
            ('unscoped tenant', '', '', tenant_a, 'member.invited', actor, false),
            ('unscoped platform', '', '', tenant_a, 'tenant.provisioned', tenant_a::text, false),
            ('cross-tenant', '', tenant_a::text, tenant_b, 'member.invited', actor, false),
            ('null tenant', '', tenant_a::text, NULL, 'member.joined', actor, false),
            ('unregistered tenant event', '', tenant_a::text, tenant_a, 'unregistered.event', actor, false),
            ('tenant provisioning', '', tenant_a::text, tenant_a, 'tenant.provisioned', tenant_a::text, false),
            ('tenant subscription', '', tenant_a::text, tenant_a, 'tenant.subscription.assigned', tenant_a::text, false),
            ('platform tenant event', '1', '', tenant_a, 'tenant.module.changed', tenant_a::text, false),
            ('unregistered platform event', '1', '', tenant_a, 'unregistered.event', tenant_a::text, false),
            ('platform null tenant', '1', '', NULL, 'tenant.provisioned', tenant_a::text, false),
            ('platform wrong aggregate', '1', '', tenant_a, 'tenant.provisioned', tenant_b::text, false),
            ('platform mixed scope', '1', tenant_a::text, tenant_a, 'tenant.provisioned', tenant_a::text, false),
            ('tenant mixed scope', '1', tenant_a::text, tenant_a, 'member.joined', actor, false)
        ) AS cases(label, platform_scope, tenant_scope, tenant_id, event_type, aggregate_id, allowed)
    LOOP
        PERFORM set_config('app.platform', test_case.platform_scope, true);
        PERFORM set_config('app.tenant_id', test_case.tenant_scope, true);
        BEGIN
            INSERT INTO public.outbox (
                event_id, event_type, schema_version, tenant_id, aggregate_id, aggregate_version,
                occurred_at, actor_ref, correlation_id, payload
            ) VALUES (
                gen_random_uuid(), test_case.event_type, 1, test_case.tenant_id, test_case.aggregate_id,
                1, now(), actor, fixture_ref, '{}'
            );
            IF NOT test_case.allowed THEN
                RAISE EXCEPTION 'outbox RLS unexpectedly allowed %', test_case.label;
            END IF;
        EXCEPTION WHEN insufficient_privilege THEN
            IF test_case.allowed OR SQLERRM NOT LIKE 'new row violates row-level security policy%' THEN
                RAISE;
            END IF;
        END;
    END LOOP;

    PERFORM set_config('app.platform', '', true);
    PERFORM set_config('app.tenant_id', tenant_a::text, true);
    FOREACH statement IN ARRAY ARRAY[
        'SELECT payload FROM public.outbox',
        'UPDATE public.outbox SET published_at = now()',
        'DELETE FROM public.outbox',
        'TRUNCATE public.outbox'
    ]
    LOOP
        BEGIN
            EXECUTE statement;
            RAISE EXCEPTION 'dexotic_app unexpectedly executed %', statement;
        EXCEPTION WHEN insufficient_privilege THEN
            NULL;
        END;
    END LOOP;

    BEGIN
        INSERT INTO public.outbox (event_id, event_type, schema_version, tenant_id, aggregate_id, aggregate_version,
                                   published_at)
        VALUES (probe, 'member.invited', 1, tenant_a, actor, 1, now());
        RAISE EXCEPTION 'dexotic_app unexpectedly inserted published_at';
    EXCEPTION WHEN insufficient_privilege THEN
        NULL;
    END;

    BEGIN
        INSERT INTO public.outbox (event_id, event_type, schema_version, tenant_id, aggregate_id, aggregate_version,
                                   created_at)
        VALUES (probe, 'member.invited', 1, tenant_a, actor, 1, now());
        RAISE EXCEPTION 'dexotic_app unexpectedly inserted created_at';
    EXCEPTION WHEN insufficient_privilege THEN
        NULL;
    END;
END $$;

RESET ROLE;

DO $$
BEGIN
    IF (SELECT count(*) FROM public.outbox WHERE correlation_id = 'be00-outbox-producer') <> 8
       OR EXISTS (SELECT FROM public.outbox WHERE correlation_id = 'be00-outbox-producer' AND published_at IS NOT NULL)
    THEN
        RAISE EXCEPTION 'expected eight newly queued, unacknowledged producer events';
    END IF;
END $$;

ROLLBACK;

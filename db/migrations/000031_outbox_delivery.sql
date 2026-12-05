-- Delivery state remains with the source event. Worker function grants and
-- ownership must be reviewed separately; no role is granted access here.
ALTER TABLE outbox
  ADD COLUMN delivery_attempts integer NOT NULL DEFAULT 0 CHECK (delivery_attempts >= 0),
  ADD COLUMN next_attempt_at timestamptz NOT NULL DEFAULT now(),
  ADD COLUMN lease_token uuid,
  ADD COLUMN lease_until timestamptz,
  ADD COLUMN dead_lettered_at timestamptz,
  ADD COLUMN last_error_code text NOT NULL DEFAULT '',
  ADD CONSTRAINT outbox_lease_pair CHECK ((lease_token IS NULL) = (lease_until IS NULL));

CREATE INDEX outbox_delivery_ready ON outbox (next_attempt_at, occurred_at, event_id)
  WHERE published_at IS NULL AND dead_lettered_at IS NULL;
CREATE INDEX outbox_aggregate_pending ON outbox (tenant_id, aggregate_id, aggregate_version)
  WHERE published_at IS NULL;

CREATE FUNCTION public.claim_outbox_event(p_lease_ms bigint, p_max_attempts integer)
RETURNS TABLE(event_id uuid, event_type text, schema_version integer, tenant_id uuid,
  aggregate_id text, aggregate_version bigint, occurred_at timestamptz, actor_ref text,
  correlation_id text, payload text, lease_token uuid, attempt integer, exhausted boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE item public.outbox%ROWTYPE; new_token uuid;
BEGIN
  IF p_lease_ms IS NULL OR p_lease_ms <= 0 OR p_lease_ms > 86400000 OR p_max_attempts IS NULL OR p_max_attempts <= 0 THEN
    RAISE EXCEPTION 'invalid relay configuration' USING ERRCODE='22023';
  END IF;
  SELECT o.* INTO item FROM public.outbox o
    WHERE o.published_at IS NULL AND o.dead_lettered_at IS NULL
      AND o.next_attempt_at <= clock_timestamp()
      AND (o.lease_until IS NULL OR o.lease_until <= clock_timestamp())
      AND NOT EXISTS (SELECT 1 FROM public.outbox previous
        WHERE previous.tenant_id IS NOT DISTINCT FROM o.tenant_id
          AND previous.aggregate_id=o.aggregate_id
          AND previous.aggregate_version<o.aggregate_version
          AND previous.published_at IS NULL)
    ORDER BY o.occurred_at,o.event_id FOR UPDATE OF o SKIP LOCKED LIMIT 1;
  IF NOT FOUND THEN RETURN; END IF;
  IF item.delivery_attempts >= p_max_attempts THEN
    UPDATE public.outbox o SET dead_lettered_at=clock_timestamp(), lease_token=NULL,
      lease_until=NULL, last_error_code='lease_expired' WHERE o.event_id=item.event_id;
    RETURN QUERY SELECT item.event_id,item.event_type,item.schema_version,item.tenant_id,
      item.aggregate_id,item.aggregate_version,item.occurred_at,item.actor_ref,
      item.correlation_id,item.payload,NULL::uuid,item.delivery_attempts,true;
    RETURN;
  END IF;
  new_token := pg_catalog.gen_random_uuid();
  UPDATE public.outbox o SET delivery_attempts=o.delivery_attempts+1, lease_token=new_token,
    lease_until=clock_timestamp()+(p_lease_ms * interval '1 millisecond') WHERE o.event_id=item.event_id;
  RETURN QUERY SELECT item.event_id,item.event_type,item.schema_version,item.tenant_id,
    item.aggregate_id,item.aggregate_version,item.occurred_at,item.actor_ref,
    item.correlation_id,item.payload,new_token,item.delivery_attempts+1,false;
END;
$$;

CREATE FUNCTION public.ack_outbox_event(p_event uuid, p_lease uuid)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  UPDATE public.outbox o SET published_at=clock_timestamp(), lease_token=NULL, lease_until=NULL,
    last_error_code='' WHERE o.event_id=p_event AND o.lease_token=p_lease
      AND o.published_at IS NULL AND o.dead_lettered_at IS NULL;
  RETURN FOUND;
END;
$$;

CREATE FUNCTION public.fail_outbox_event(p_event uuid, p_lease uuid, p_max_attempts integer,
  p_delay_ms bigint, p_error_code text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF p_max_attempts IS NULL OR p_max_attempts <= 0 OR p_delay_ms IS NULL OR p_delay_ms <= 0 OR p_delay_ms > 86400000
    OR p_error_code IS NULL OR p_error_code NOT IN ('delivery_failed','invalid_envelope') THEN
    RAISE EXCEPTION 'invalid relay failure' USING ERRCODE='22023';
  END IF;
  UPDATE public.outbox o SET lease_token=NULL, lease_until=NULL, last_error_code=p_error_code,
    dead_lettered_at=CASE WHEN o.delivery_attempts >= p_max_attempts THEN clock_timestamp() ELSE NULL END,
    next_attempt_at=clock_timestamp()+(p_delay_ms * interval '1 millisecond')
    WHERE o.event_id=p_event AND o.lease_token=p_lease AND o.published_at IS NULL AND o.dead_lettered_at IS NULL;
  RETURN FOUND;
END;
$$;

REVOKE ALL ON FUNCTION public.claim_outbox_event(bigint,integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.ack_outbox_event(uuid,uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.fail_outbox_event(uuid,uuid,integer,bigint,text) FROM PUBLIC;

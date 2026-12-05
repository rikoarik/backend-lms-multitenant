-- Existing inbox rows have no fingerprint and remain explicitly unverifiable.
ALTER TABLE consumer_inbox ADD COLUMN tenant_id uuid, ADD COLUMN event_fingerprint text;
ALTER TABLE consumer_inbox ADD CONSTRAINT consumer_inbox_fingerprint_format
  CHECK (event_fingerprint IS NULL OR event_fingerprint ~ '^[0-9a-f]{64}$');

CREATE FUNCTION public.register_consumer_event(p_consumer text, p_event uuid, p_tenant uuid, p_fingerprint text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF p_consumer IS NULL OR length(p_consumer)=0 OR length(p_consumer)>128 OR p_consumer<>btrim(p_consumer)
    OR p_event IS NULL OR p_event='00000000-0000-0000-0000-000000000000'::uuid
    OR p_fingerprint IS NULL OR p_fingerprint !~ '^[0-9a-f]{64}$'
    OR p_tenant='00000000-0000-0000-0000-000000000000'::uuid THEN
    RAISE EXCEPTION 'invalid consumer event' USING ERRCODE='22023';
  END IF;
  IF (p_tenant IS NULL AND NULLIF(current_setting('app.tenant_id',true),'') IS NOT NULL)
    OR (p_tenant IS NOT NULL AND p_tenant::text IS DISTINCT FROM NULLIF(current_setting('app.tenant_id',true),'')) THEN
    RAISE EXCEPTION 'consumer tenant scope mismatch' USING ERRCODE='42501';
  END IF;
  INSERT INTO public.consumer_inbox(consumer,event_id,tenant_id,event_fingerprint)
    VALUES (p_consumer,p_event,p_tenant,p_fingerprint)
    ON CONFLICT ON CONSTRAINT consumer_inbox_pkey DO NOTHING;
  RETURN FOUND;
END;
$$;

CREATE FUNCTION public.read_consumer_event(p_consumer text, p_event uuid, p_tenant uuid)
RETURNS TABLE(event_fingerprint text) LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF (p_tenant IS NULL AND NULLIF(current_setting('app.tenant_id',true),'') IS NOT NULL)
    OR (p_tenant IS NOT NULL AND p_tenant::text IS DISTINCT FROM NULLIF(current_setting('app.tenant_id',true),'')) THEN
    RAISE EXCEPTION 'consumer tenant scope mismatch' USING ERRCODE='42501';
  END IF;
  RETURN QUERY SELECT i.event_fingerprint FROM public.consumer_inbox i
    WHERE i.consumer=p_consumer AND i.event_id=p_event AND i.tenant_id IS NOT DISTINCT FROM p_tenant;
END;
$$;
REVOKE ALL ON FUNCTION public.register_consumer_event(text,uuid,uuid,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.read_consumer_event(text,uuid,uuid) FROM PUBLIC;

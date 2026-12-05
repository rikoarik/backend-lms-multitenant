-- Inline the scope creation into the session-bound entry point, then remove
-- the older unbound function and all its explicit grants. DROP has no CASCADE:
-- unexpected dependents must be reviewed rather than silently removed.
CREATE OR REPLACE FUNCTION public.begin_verified_tenant_provisioning(
  p_tenant uuid, p_actor uuid, p_key_hash text, p_slug text, p_name text,
  p_preset text, p_lifecycle text, p_plan text, p_created timestamptz, p_updated timestamptz,
  p_email text, p_session_hash text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF NOT public.lock_verified_provisioning_session(p_actor,p_email,p_session_hash) THEN
    RAISE EXCEPTION 'verified session required' USING ERRCODE='42501';
  END IF;
  IF p_lifecycle <> 'trial' OR NULLIF(btrim(p_plan), '') IS NULL THEN
    RAISE EXCEPTION 'invalid initial tenant state' USING ERRCODE='22023';
  END IF;
  IF p_actor::text IS DISTINCT FROM NULLIF(current_setting('app.actor_id', true), '') THEN
    RAISE EXCEPTION 'provisioning actor mismatch' USING ERRCODE='42501';
  END IF;
  PERFORM 1 FROM public.tenant_provisioning_requests
    WHERE actor_id=p_actor AND key_hash=p_key_hash AND tenant_id IS NULL FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'provisioning request unavailable' USING ERRCODE='42501'; END IF;
  INSERT INTO public.tenants(id,slug,name,preset,lifecycle,plan_name,created_at,updated_at)
    VALUES (p_tenant,p_slug,p_name,p_preset,p_lifecycle,p_plan,p_created,p_updated);
  INSERT INTO public.provisioning_scopes(tenant_id,actor_id,key_hash,transaction_id)
    VALUES (p_tenant,p_actor,p_key_hash,pg_current_xact_id());
END;
$$;

DROP FUNCTION public.begin_tenant_provisioning(uuid,uuid,text,text,text,text,text,text,timestamptz,timestamptz);

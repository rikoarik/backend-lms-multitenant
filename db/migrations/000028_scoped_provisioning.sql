-- Transaction-bound bootstrap scope, written only by the functions below.
-- Function ownership and grants must be reviewed before deployment.
CREATE TABLE provisioning_scopes (
  tenant_id uuid PRIMARY KEY REFERENCES tenants(id),
  actor_id uuid NOT NULL REFERENCES users(id),
  key_hash text NOT NULL,
  transaction_id xid8 NOT NULL,
  membership_id uuid,
  initialized boolean NOT NULL DEFAULT false,
  UNIQUE (actor_id, key_hash, transaction_id)
);
ALTER TABLE provisioning_scopes ENABLE ROW LEVEL SECURITY;

CREATE FUNCTION public.is_current_provisioning_scope(p_tenant uuid, p_actor uuid)
RETURNS boolean LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
  SELECT EXISTS (SELECT 1 FROM public.provisioning_scopes
    WHERE tenant_id=p_tenant AND actor_id=p_actor AND transaction_id=pg_current_xact_id())
$$;

CREATE FUNCTION public.begin_tenant_provisioning(
  p_tenant uuid, p_actor uuid, p_key_hash text, p_slug text, p_name text,
  p_preset text, p_lifecycle text, p_plan text, p_created timestamptz, p_updated timestamptz
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF p_lifecycle <> 'trial' OR NULLIF(btrim(p_plan), '') IS NULL THEN
    RAISE EXCEPTION 'invalid initial tenant state' USING ERRCODE='22023';
  END IF;
  IF p_actor::text IS DISTINCT FROM NULLIF(current_setting('app.actor_id', true), '') THEN
    RAISE EXCEPTION 'provisioning actor mismatch' USING ERRCODE='42501';
  END IF;
  PERFORM 1 FROM public.tenant_provisioning_requests
    WHERE actor_id=p_actor AND key_hash=p_key_hash AND tenant_id IS NULL FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'provisioning request unavailable' USING ERRCODE='42501'; END IF;
  PERFORM 1 FROM public.users WHERE id=p_actor AND email_verified=true AND deleted_at IS NULL FOR SHARE;
  IF NOT FOUND THEN RAISE EXCEPTION 'verified actor required' USING ERRCODE='42501'; END IF;
  INSERT INTO public.tenants(id,slug,name,preset,lifecycle,plan_name,created_at,updated_at)
    VALUES (p_tenant,p_slug,p_name,p_preset,p_lifecycle,p_plan,p_created,p_updated);
  INSERT INTO public.provisioning_scopes(tenant_id,actor_id,key_hash,transaction_id)
    VALUES (p_tenant,p_actor,p_key_hash,pg_current_xact_id());
END;
$$;

CREATE FUNCTION public.create_provisioning_owner(p_tenant uuid, p_actor uuid, p_membership uuid, p_created timestamptz)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  UPDATE public.provisioning_scopes SET membership_id=p_membership
    WHERE tenant_id=p_tenant AND actor_id=p_actor AND transaction_id=pg_current_xact_id() AND membership_id IS NULL;
  IF NOT FOUND THEN RAISE EXCEPTION 'provisioning scope unavailable' USING ERRCODE='42501'; END IF;
  INSERT INTO public.memberships(id,tenant_id,user_id,status,created_at)
    VALUES (p_membership,p_tenant,p_actor,'active',p_created);
END;
$$;

CREATE FUNCTION public.initialize_provisioning_organization(
  p_tenant uuid, p_actor uuid, p_membership uuid, p_branch uuid, p_branch_code text,
  p_branch_name text, p_timezone text, p_role uuid, p_role_key text, p_role_name text,
  p_grant uuid, p_permissions text[], p_created timestamptz
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE permission_key text; inserted integer;
BEGIN
  UPDATE public.provisioning_scopes SET initialized=true
    WHERE tenant_id=p_tenant AND actor_id=p_actor AND transaction_id=pg_current_xact_id()
      AND membership_id=p_membership AND initialized=false;
  IF NOT FOUND OR cardinality(p_permissions) IS NULL OR cardinality(p_permissions)=0 THEN
    RAISE EXCEPTION 'organization bootstrap unavailable' USING ERRCODE='42501';
  END IF;
  INSERT INTO public.branches(id,tenant_id,code,name,status,timezone,address,created_at)
    VALUES (p_branch,p_tenant,p_branch_code,p_branch_name,'active',p_timezone,'',p_created);
  INSERT INTO public.roles(id,tenant_id,key,name,system,created_at)
    VALUES (p_role,p_tenant,p_role_key,p_role_name,true,p_created);
  FOREACH permission_key IN ARRAY p_permissions LOOP
    INSERT INTO public.role_permissions(tenant_id,role_id,permission_id)
      SELECT p_tenant,p_role,id FROM public.permissions WHERE key=permission_key;
    GET DIAGNOSTICS inserted = ROW_COUNT;
    IF inserted <> 1 THEN RAISE EXCEPTION 'owner permission policy unavailable' USING ERRCODE='P0001'; END IF;
  END LOOP;
  INSERT INTO public.role_grants(id,tenant_id,membership_id,role_id,branch_id,granted_by,created_at)
    VALUES (p_grant,p_tenant,p_membership,p_role,NULL,p_actor,p_created);
END;
$$;

CREATE FUNCTION public.end_tenant_provisioning(p_tenant uuid, p_actor uuid)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  DELETE FROM public.provisioning_scopes WHERE tenant_id=p_tenant AND actor_id=p_actor
    AND transaction_id=pg_current_xact_id() AND initialized=true
    AND EXISTS (SELECT 1 FROM public.tenant_provisioning_requests r
      JOIN public.tenants t ON t.id=r.tenant_id
      WHERE r.actor_id=p_actor AND r.key_hash=provisioning_scopes.key_hash
        AND r.tenant_id=p_tenant AND r.tenant_slug=t.slug::text)
    AND EXISTS (SELECT 1 FROM public.outbox o WHERE o.tenant_id=p_tenant
      AND o.event_type='tenant.provisioned' AND o.aggregate_id=p_tenant::text);
  IF NOT FOUND THEN RAISE EXCEPTION 'provisioning scope incomplete' USING ERRCODE='42501'; END IF;
END;
$$;

CREATE FUNCTION public.require_closed_provisioning_scope()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM public.provisioning_scopes
    WHERE tenant_id=NEW.tenant_id AND transaction_id=NEW.transaction_id) THEN
    RAISE EXCEPTION 'provisioning scope left open' USING ERRCODE='23514';
  END IF;
  RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER provisioning_scope_must_close
  AFTER INSERT ON provisioning_scopes DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION public.require_closed_provisioning_scope();

CREATE POLICY outbox_tenant_provisioned_insert ON outbox FOR INSERT
  WITH CHECK (event_type='tenant.provisioned'
    AND tenant_id::text = NULLIF(current_setting('app.tenant_id', true), '')
    AND public.is_current_provisioning_scope(tenant_id, NULLIF(current_setting('app.actor_id', true), '')::uuid));

REVOKE ALL ON FUNCTION public.is_current_provisioning_scope(uuid,uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.begin_tenant_provisioning(uuid,uuid,text,text,text,text,text,text,timestamptz,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.create_provisioning_owner(uuid,uuid,uuid,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.initialize_provisioning_organization(uuid,uuid,uuid,uuid,text,text,text,uuid,text,text,uuid,text[],timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.end_tenant_provisioning(uuid,uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.require_closed_provisioning_scope() FROM PUBLIC;

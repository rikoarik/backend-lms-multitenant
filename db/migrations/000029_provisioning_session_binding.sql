-- Lock the verified session and user together; evaluate expiry after locks are
-- acquired so an expired session cannot pass while waiting for a row lock.
CREATE FUNCTION public.lock_verified_provisioning_session(p_actor uuid, p_email text, p_session_hash text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE session_expiry timestamptz;
BEGIN
  SELECT s.expires_at INTO session_expiry FROM public.sessions s
  JOIN public.users u ON u.id=s.user_id
  WHERE u.id=p_actor AND u.email OPERATOR(public.=) p_email::public.citext
    AND u.email_verified=true AND u.deleted_at IS NULL
    AND s.refresh_token_hash=p_session_hash AND s.revoked_at IS NULL
  FOR SHARE OF u,s;
  RETURN FOUND AND session_expiry > clock_timestamp();
END;
$$;

CREATE FUNCTION public.begin_verified_tenant_provisioning(
  p_tenant uuid, p_actor uuid, p_key_hash text, p_slug text, p_name text,
  p_preset text, p_lifecycle text, p_plan text, p_created timestamptz, p_updated timestamptz,
  p_email text, p_session_hash text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF NOT public.lock_verified_provisioning_session(p_actor,p_email,p_session_hash) THEN
    RAISE EXCEPTION 'verified session required' USING ERRCODE='42501';
  END IF;
  PERFORM public.begin_tenant_provisioning(p_tenant,p_actor,p_key_hash,p_slug,p_name,
    p_preset,p_lifecycle,p_plan,p_created,p_updated);
END;
$$;
REVOKE ALL ON FUNCTION public.lock_verified_provisioning_session(uuid,text,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.begin_verified_tenant_provisioning(uuid,uuid,text,text,text,text,text,text,timestamptz,timestamptz,text,text) FROM PUBLIC;
-- Existing explicit grants to begin_tenant_provisioning must be revoked by the
-- deployment owner in the same rollout; PUBLIC was revoked in migration 000028.

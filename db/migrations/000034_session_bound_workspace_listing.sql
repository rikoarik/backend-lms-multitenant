-- The caller must possess the verified session digest, not only a user ID.
-- Deployment must explicitly grant the new functions; no grants are assumed.
CREATE FUNCTION public.lock_workspace_listing_session(p_actor uuid, p_session_hash text)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE expiry timestamptz;
BEGIN
  SELECT s.expires_at INTO expiry FROM public.sessions s JOIN public.users u ON u.id=s.user_id
    WHERE u.id=p_actor AND u.email_verified=true AND u.deleted_at IS NULL
      AND s.refresh_token_hash=p_session_hash AND s.revoked_at IS NULL FOR SHARE OF u,s;
  RETURN FOUND AND expiry>clock_timestamp();
END;
$$;

CREATE FUNCTION public.list_active_workspaces(p_actor uuid, p_session_hash text)
RETURNS TABLE (tenant_id uuid, tenant_name text, slug text, preset text)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF NOT public.lock_workspace_listing_session(p_actor,p_session_hash) THEN
    RAISE EXCEPTION 'session invalid' USING ERRCODE='42501';
  END IF;
  RETURN QUERY SELECT t.id,t.name,t.slug::text,t.preset
    FROM public.tenants t JOIN public.memberships m ON m.tenant_id=t.id
    WHERE m.user_id=p_actor AND m.status='active' ORDER BY t.name,t.id;
END;
$$;

CREATE FUNCTION public.list_pending_invitations(p_actor uuid, p_session_hash text)
RETURNS TABLE (invitation_id uuid, tenant_id uuid, tenant_name text, tenant_slug text, role_key text, expires_at timestamptz)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF NOT public.lock_workspace_listing_session(p_actor,p_session_hash) THEN
    RAISE EXCEPTION 'session invalid' USING ERRCODE='42501';
  END IF;
  RETURN QUERY SELECT i.id,t.id,t.name,t.slug::text,i.role,i.expires_at
    FROM public.users u JOIN public.invitations i ON i.email OPERATOR(public.=) u.email
    JOIN public.tenants t ON t.id=i.tenant_id
    WHERE u.id=p_actor AND i.accepted_at IS NULL AND i.expires_at>clock_timestamp()
    ORDER BY i.expires_at,i.id;
END;
$$;

REVOKE ALL ON FUNCTION public.lock_workspace_listing_session(uuid,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.list_active_workspaces(uuid,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.list_pending_invitations(uuid,text) FROM PUBLIC;

-- Remove the actor-only entry points and grants; fail on unexpected dependents.
DROP FUNCTION public.list_active_workspaces(uuid);
DROP FUNCTION public.list_pending_invitations(uuid);

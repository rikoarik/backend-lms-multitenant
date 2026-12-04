-- Only invitations for the actor's verified current email are visible.
-- The result omits recipient address, invitation token and token hash.
CREATE FUNCTION public.list_pending_invitations(p_actor uuid)
RETURNS TABLE (invitation_id uuid, tenant_id uuid, tenant_name text, tenant_slug text, role_key text, expires_at timestamptz)
LANGUAGE sql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog
AS $$
  SELECT i.id, t.id, t.name, t.slug::text, i.role, i.expires_at
  FROM public.users u
  JOIN public.invitations i ON i.email OPERATOR(public.=) u.email
  JOIN public.tenants t ON t.id=i.tenant_id
  WHERE u.id=p_actor AND u.email_verified=true AND u.deleted_at IS NULL
    AND i.accepted_at IS NULL AND i.expires_at>clock_timestamp()
  ORDER BY i.expires_at, i.id
$$;
REVOKE ALL ON FUNCTION public.list_pending_invitations(uuid) FROM PUBLIC;

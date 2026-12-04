-- Resolve only active memberships for a verified actor. Tenant lifecycle
-- decisions are enforced by the calling application policy.
CREATE FUNCTION public.resolve_active_membership(p_actor uuid, p_slug text)
RETURNS TABLE (tenant_id uuid, lifecycle text)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $$
  SELECT t.id, t.lifecycle
  FROM public.tenants t JOIN public.memberships m ON m.tenant_id=t.id
  WHERE t.slug OPERATOR(public.=) p_slug::public.citext
    AND m.user_id=p_actor AND m.status='active'
$$;
REVOKE ALL ON FUNCTION public.resolve_active_membership(uuid,text) FROM PUBLIC;

-- Narrow global listing for an authenticated actor. Deployment grants execution
-- only to the API role after session verification has been configured.
CREATE FUNCTION public.list_active_workspaces(p_actor uuid)
RETURNS TABLE (tenant_id uuid, tenant_name text, slug text, preset text)
LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog
AS $$
  SELECT t.id, t.name, t.slug::text, t.preset
  FROM public.tenants t JOIN public.memberships m ON m.tenant_id=t.id
  WHERE m.user_id=p_actor AND m.status='active'
  ORDER BY t.name, t.id
$$;
REVOKE ALL ON FUNCTION public.list_active_workspaces(uuid) FROM PUBLIC;

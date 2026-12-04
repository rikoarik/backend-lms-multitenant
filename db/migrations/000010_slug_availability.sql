-- Narrow global projection. The migration owner must own public.tenants.
-- Deployment grants EXECUTE on this function to the API role explicitly.
CREATE FUNCTION public.tenant_slug_exists(candidate text)
RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
  SELECT EXISTS (SELECT 1 FROM public.tenants WHERE slug OPERATOR(public.=) candidate::public.citext)
$$;
REVOKE ALL ON FUNCTION public.tenant_slug_exists(text) FROM PUBLIC;

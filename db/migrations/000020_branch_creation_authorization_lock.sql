-- Hold the exact tenant, membership, grant and permission rows used to authorize a
-- branch creation until its transaction finishes. This serializes changes to
-- those rows with the protected write without granting UPDATE to the API role.
CREATE FUNCTION public.lock_branch_creation_authorization(p_actor uuid)
RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $$
DECLARE
  authorized boolean;
BEGIN
  SELECT true INTO authorized
  FROM public.memberships m
  JOIN public.tenants t ON t.id=m.tenant_id
  JOIN public.role_grants rg ON rg.tenant_id=m.tenant_id AND rg.membership_id=m.id
  JOIN public.role_permissions rp ON rp.tenant_id=rg.tenant_id AND rp.role_id=rg.role_id
  JOIN public.permissions p ON p.id=rp.permission_id
  WHERE m.tenant_id::text = NULLIF(current_setting('app.tenant_id', true), '')
    AND m.user_id=p_actor AND m.status='active'
    AND t.lifecycle IN ('trial', 'active', 'past_due')
    AND rg.branch_id IS NULL AND p.key='org:write'
  LIMIT 1
  FOR SHARE OF t, m, rg, rp, p;
  RETURN COALESCE(authorized, false);
END;
$$;
REVOKE ALL ON FUNCTION public.lock_branch_creation_authorization(uuid) FROM PUBLIC;

-- Resolve and lock the verified account matching the authenticated actor and
-- submitted owner address. The address alone never identifies the actor.
CREATE FUNCTION public.lock_verified_provisioning_owner(p_actor uuid, p_email text)
RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $$
DECLARE verified boolean;
BEGIN
  SELECT true INTO verified FROM public.users
  WHERE id=p_actor AND email OPERATOR(public.=) p_email::public.citext
    AND email_verified=true AND deleted_at IS NULL
  FOR SHARE;
  RETURN COALESCE(verified, false);
END;
$$;
REVOKE ALL ON FUNCTION public.lock_verified_provisioning_owner(uuid,text) FROM PUBLIC;

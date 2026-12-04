-- Only a narrowly granted provisioning role may verify and lock an actor.
-- The row lock serializes verified-identity revocation with provisioning.
CREATE FUNCTION public.lock_verified_provisioning_actor(p_actor uuid)
RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $$
DECLARE verified boolean;
BEGIN
  SELECT true INTO verified FROM public.users
  WHERE id=p_actor AND email_verified=true AND deleted_at IS NULL
  FOR SHARE;
  RETURN COALESCE(verified, false);
END;
$$;
REVOKE ALL ON FUNCTION public.lock_verified_provisioning_actor(uuid) FROM PUBLIC;

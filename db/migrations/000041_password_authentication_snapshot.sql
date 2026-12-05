-- Only the trusted authentication verifier may read the password hash and
-- credential version together. The API/session roles must not receive access.
CREATE FUNCTION public.read_password_authentication_snapshot(p_email text)
RETURNS TABLE(user_id uuid,password_hash text,authentication_version bigint)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
  SELECT u.id,u.password_hash,u.authentication_version FROM public.users u
  WHERE u.email OPERATOR(public.=) p_email::public.citext
    AND u.email_verified=true AND u.deleted_at IS NULL AND u.password_hash IS NOT NULL
$$;
REVOKE ALL ON FUNCTION public.read_password_authentication_snapshot(text) FROM PUBLIC;

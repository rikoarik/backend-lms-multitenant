-- The migration owner must own public.users and public.sessions.
-- Only a separately granted API role may resolve an opaque session hash.
CREATE FUNCTION public.resolve_active_session(candidate_hash text)
RETURNS uuid
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
  SELECT u.id
  FROM public.sessions s
  JOIN public.users u ON u.id = s.user_id
  WHERE s.refresh_token_hash = candidate_hash
    AND s.revoked_at IS NULL
    AND s.expires_at > clock_timestamp()
    AND u.email_verified = true
    AND u.deleted_at IS NULL
$$;
REVOKE ALL ON FUNCTION public.resolve_active_session(text) FROM PUBLIC;

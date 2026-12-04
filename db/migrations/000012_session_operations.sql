-- These functions must be owned by a narrowly privileged role able to operate
-- on users, sessions and authentication_proofs. Grant EXECUTE only to the API.
CREATE FUNCTION public.issue_proven_session(
  p_session_id uuid, p_user_id uuid, p_session_hash text, p_proof_hash text,
  p_device text, p_ip text, p_expires timestamptz, p_created timestamptz
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $$
DECLARE affected integer;
BEGIN
  IF p_expires <= clock_timestamp() THEN
    RETURN false;
  END IF;
  UPDATE public.authentication_proofs SET consumed_at=clock_timestamp()
  WHERE proof_hash=p_proof_hash AND user_id=p_user_id AND consumed_at IS NULL
    AND expires_at>clock_timestamp()
    AND EXISTS (SELECT 1 FROM public.users WHERE id=p_user_id AND email_verified=true AND deleted_at IS NULL);
  GET DIAGNOSTICS affected = ROW_COUNT;
  IF affected <> 1 THEN RETURN false; END IF;
  INSERT INTO public.sessions(id,user_id,refresh_token_hash,device,ip,expires_at,created_at)
    VALUES (p_session_id,p_user_id,p_session_hash,p_device,p_ip,p_expires,p_created);
  RETURN true;
END
$$;

CREATE FUNCTION public.revoke_owned_session(p_user_id uuid, p_session_hash text)
RETURNS void
LANGUAGE sql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog
AS $$
  UPDATE public.sessions SET revoked_at=clock_timestamp()
  WHERE user_id=p_user_id AND refresh_token_hash=p_session_hash AND revoked_at IS NULL
$$;

REVOKE ALL ON FUNCTION public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.revoke_owned_session(uuid,text) FROM PUBLIC;

-- Only the trusted identity-verification adapter may execute this function.
-- Its owner must have the minimum access needed to users and authentication_proofs.
CREATE FUNCTION public.record_authentication_proof(
  p_user_id uuid, p_proof_hash text, p_expires timestamptz
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog
AS $$
DECLARE affected integer;
BEGIN
  IF p_expires <= clock_timestamp() THEN RETURN false; END IF;
  INSERT INTO public.authentication_proofs(proof_hash,user_id,expires_at)
    SELECT p_proof_hash,u.id,p_expires FROM public.users u
    WHERE u.id=p_user_id AND u.email_verified=true AND u.deleted_at IS NULL;
  GET DIAGNOSTICS affected = ROW_COUNT;
  RETURN affected = 1;
END
$$;
REVOKE ALL ON FUNCTION public.record_authentication_proof(uuid,text,timestamptz) FROM PUBLIC;

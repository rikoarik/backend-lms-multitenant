-- Authentication proofs must match the credential state captured before the
-- trusted verifier authenticates. This does not revoke existing sessions.
ALTER TABLE users ADD COLUMN authentication_version bigint NOT NULL DEFAULT 0 CHECK (authentication_version>=0);
ALTER TABLE authentication_proofs ADD COLUMN authentication_version bigint NOT NULL DEFAULT 0 CHECK (authentication_version>=0);

-- Older outstanding proofs cannot demonstrate which credential state was verified.
UPDATE authentication_proofs SET consumed_at=clock_timestamp() WHERE consumed_at IS NULL;

CREATE FUNCTION public.advance_authentication_version()
RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog
AS $$
BEGIN
  IF NEW.password_hash IS DISTINCT FROM OLD.password_hash OR NEW.email IS DISTINCT FROM OLD.email
     OR NEW.email_verified IS DISTINCT FROM OLD.email_verified OR NEW.deleted_at IS DISTINCT FROM OLD.deleted_at THEN
    NEW.authentication_version:=OLD.authentication_version+1;
  ELSE
    NEW.authentication_version:=OLD.authentication_version;
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER advance_authentication_version_before_update BEFORE UPDATE ON public.users
FOR EACH ROW EXECUTE FUNCTION public.advance_authentication_version();
REVOKE ALL ON FUNCTION public.advance_authentication_version() FROM PUBLIC;

-- The verifier must load this version alongside the credential snapshot it
-- will verify, not after authentication has already completed.
CREATE FUNCTION public.read_authentication_version(p_user uuid)
RETURNS bigint LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
  SELECT u.authentication_version FROM public.users u
  WHERE u.id=p_user AND u.email_verified=true AND u.deleted_at IS NULL
$$;
REVOKE ALL ON FUNCTION public.read_authentication_version(uuid) FROM PUBLIC;

CREATE FUNCTION public.record_authentication_proof(p_user_id uuid,p_version bigint,p_proof_hash text,p_expires timestamptz)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
BEGIN
  IF p_user_id IS NULL OR p_version IS NULL OR p_version<0 OR p_proof_hash IS NULL OR p_proof_hash !~ '^[0-9a-f]{64}$'
    OR p_expires IS NULL OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  PERFORM 1 FROM public.users u WHERE u.id=p_user_id AND u.email_verified=true AND u.deleted_at IS NULL
    AND u.authentication_version=p_version FOR SHARE;
  IF NOT FOUND OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  INSERT INTO public.authentication_proofs(proof_hash,user_id,authentication_version,expires_at)
    VALUES(p_proof_hash,p_user_id,p_version,p_expires);
  RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION public.record_authentication_proof(uuid,bigint,text,timestamptz) FROM PUBLIC;

CREATE OR REPLACE FUNCTION public.issue_proven_session(
  p_session_id uuid,p_user_id uuid,p_session_hash text,p_proof_hash text,
  p_device text,p_ip text,p_expires timestamptz,p_created timestamptz
) RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
DECLARE current_version bigint; proof_expiry timestamptz;
BEGIN
  IF p_session_id IS NULL OR p_user_id IS NULL OR p_session_hash IS NULL OR p_proof_hash IS NULL
    OR p_expires IS NULL OR p_created IS NULL OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  SELECT u.authentication_version INTO current_version FROM public.users u
    WHERE u.id=p_user_id AND u.email_verified=true AND u.deleted_at IS NULL FOR SHARE;
  IF NOT FOUND OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  SELECT expires_at INTO proof_expiry FROM public.authentication_proofs
    WHERE proof_hash=p_proof_hash AND user_id=p_user_id AND authentication_version=current_version
      AND consumed_at IS NULL FOR UPDATE;
  IF NOT FOUND OR proof_expiry<=clock_timestamp() OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  UPDATE public.authentication_proofs SET consumed_at=clock_timestamp() WHERE proof_hash=p_proof_hash;
  INSERT INTO public.sessions(id,user_id,refresh_token_hash,device,ip,expires_at,created_at)
    VALUES(p_session_id,p_user_id,p_session_hash,p_device,p_ip,p_expires,p_created);
  RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz) FROM PUBLIC;

-- Drop the actor-only issuer and its grants; unexpected dependencies block migration.
DROP FUNCTION public.record_authentication_proof(uuid,text,timestamptz);

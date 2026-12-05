-- The issuer and consumer are distinct trusted roles. Issuer access can mint
-- challenges and must never be exposed to public callers. No grants are made.
CREATE TABLE email_verification_challenges (
  challenge_hash text PRIMARY KEY CHECK (challenge_hash ~ '^[0-9a-f]{64}$'),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  email public.citext NOT NULL,
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz
);
ALTER TABLE email_verification_challenges ENABLE ROW LEVEL SECURITY;

-- Invalidate all outstanding tokens when the address changes, including when
-- it later changes back. The user row lock is held before challenge rows.
CREATE FUNCTION public.invalidate_email_challenges_on_change()
RETURNS trigger LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  UPDATE public.email_verification_challenges SET consumed_at=clock_timestamp()
    WHERE user_id=NEW.id AND consumed_at IS NULL;
  RETURN NEW;
END;
$$;
CREATE TRIGGER invalidate_email_challenges_after_change
AFTER UPDATE OF email ON public.users FOR EACH ROW
WHEN (OLD.email IS DISTINCT FROM NEW.email)
EXECUTE FUNCTION public.invalidate_email_challenges_on_change();
REVOKE ALL ON FUNCTION public.invalidate_email_challenges_on_change() FROM PUBLIC;

CREATE FUNCTION public.issue_email_challenge(p_email text,p_hash text,p_expires timestamptz)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE target uuid; target_email public.citext;
BEGIN
  IF p_email IS NULL OR p_hash IS NULL OR p_hash !~ '^[0-9a-f]{64}$'
    OR p_expires IS NULL OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  SELECT u.id,u.email INTO target,target_email FROM public.users u
    WHERE u.email OPERATOR(public.=) p_email::public.citext AND u.deleted_at IS NULL AND u.email_verified=false FOR SHARE;
  IF NOT FOUND THEN RETURN false; END IF;
  IF p_expires<=clock_timestamp() THEN RETURN false; END IF;
  INSERT INTO public.email_verification_challenges(challenge_hash,user_id,email,expires_at)
    VALUES(p_hash,target,target_email,p_expires);
  RETURN true;
END;
$$;

CREATE FUNCTION public.consume_email_challenge(p_hash text)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE target uuid; item public.email_verification_challenges%ROWTYPE; current_email public.citext;
BEGIN
  IF p_hash IS NULL OR p_hash !~ '^[0-9a-f]{64}$' THEN RETURN false; END IF;
  SELECT user_id INTO target FROM public.email_verification_challenges WHERE challenge_hash=p_hash;
  IF NOT FOUND THEN RETURN false; END IF;
  SELECT u.email INTO current_email FROM public.users u WHERE u.id=target AND u.deleted_at IS NULL AND u.email_verified=false FOR UPDATE;
  IF NOT FOUND THEN RETURN false; END IF;
  SELECT * INTO item FROM public.email_verification_challenges WHERE challenge_hash=p_hash AND user_id=target FOR UPDATE;
  IF NOT FOUND OR item.consumed_at IS NOT NULL OR item.expires_at<=clock_timestamp()
    OR NOT (item.email OPERATOR(public.=) current_email) THEN RETURN false; END IF;
  UPDATE public.email_verification_challenges SET consumed_at=clock_timestamp() WHERE challenge_hash=p_hash;
  UPDATE public.users SET email_verified=true,updated_at=clock_timestamp() WHERE id=target;
  RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION public.issue_email_challenge(text,text,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.consume_email_challenge(text) FROM PUBLIC;

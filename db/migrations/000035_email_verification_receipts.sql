-- Only a trusted identity verification service may call this function. It
-- must validate the assertion and bind it to the intended user and email.
-- No runtime grants are made here.
CREATE TABLE email_verification_receipts (
  receipt_hash text PRIMARY KEY CHECK (receipt_hash ~ '^[0-9a-f]{64}$'),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  verified_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE email_verification_receipts ENABLE ROW LEVEL SECURITY;

CREATE FUNCTION public.confirm_verified_email(p_user uuid, p_email text, p_receipt_hash text)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE inserted boolean;
BEGIN
  IF p_user IS NULL OR p_email IS NULL OR p_receipt_hash IS NULL OR p_receipt_hash !~ '^[0-9a-f]{64}$' THEN RETURN false; END IF;
  PERFORM 1 FROM public.users u WHERE u.id=p_user AND u.email OPERATOR(public.=) p_email::public.citext
    AND u.email_verified=false AND u.deleted_at IS NULL FOR UPDATE;
  IF NOT FOUND THEN RETURN false; END IF;
  INSERT INTO public.email_verification_receipts(receipt_hash,user_id) VALUES (p_receipt_hash,p_user)
    ON CONFLICT DO NOTHING RETURNING true INTO inserted;
  IF NOT COALESCE(inserted,false) THEN RETURN false; END IF;
  UPDATE public.users SET email_verified=true,updated_at=clock_timestamp() WHERE id=p_user;
  RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION public.confirm_verified_email(uuid,text,text) FROM PUBLIC;

-- Registration may create only an unverified identity. Execution is reserved
-- for the registration service; no runtime grants are made by this migration.
CREATE FUNCTION public.register_unverified_user(p_id uuid,p_email text,p_display_name text,p_password_hash text)
RETURNS TABLE(created_at timestamptz,updated_at timestamptz)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
BEGIN
  IF p_id IS NULL OR p_email IS NULL OR length(p_email)=0 OR length(p_email)>320
    OR p_display_name IS NULL OR length(btrim(p_display_name))=0 OR length(p_display_name)>120
    OR p_password_hash IS NULL OR length(p_password_hash)<>60
    THEN RAISE EXCEPTION 'invalid registration' USING ERRCODE='22023'; END IF;
  RETURN QUERY INSERT INTO public.users(id,email,display_name,password_hash,email_verified)
    VALUES(p_id,p_email,p_display_name,p_password_hash,false) ON CONFLICT DO NOTHING
    RETURNING users.created_at,users.updated_at;
END;
$$;
REVOKE ALL ON FUNCTION public.register_unverified_user(uuid,text,text,text) FROM PUBLIC;

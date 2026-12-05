-- Ciphertext holds only an encrypted address, never a verification token.
-- Issuer and worker grants and function owners require separate review.
CREATE TABLE email_delivery_jobs (
  id uuid PRIMARY KEY,
  key_id text NOT NULL CHECK (key_id ~ '^[a-zA-Z0-9_-]{1,64}$'),
  ciphertext bytea CHECK (octet_length(ciphertext) BETWEEN 29 AND 1024),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  expires_at timestamptz NOT NULL,
  available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts>=0),
  lease_token uuid,
  lease_until timestamptz,
  completed_at timestamptz,
  failed_at timestamptz,
  CHECK ((lease_token IS NULL)=(lease_until IS NULL)),
  CHECK ((completed_at IS NULL AND failed_at IS NULL AND ciphertext IS NOT NULL)
    OR ((completed_at IS NOT NULL OR failed_at IS NOT NULL) AND ciphertext IS NULL))
);
CREATE INDEX email_delivery_jobs_ready ON email_delivery_jobs(available_at,created_at,id)
  WHERE completed_at IS NULL AND failed_at IS NULL;
ALTER TABLE email_delivery_jobs ENABLE ROW LEVEL SECURITY;

CREATE FUNCTION public.enqueue_email_delivery(p_id uuid,p_key_id text,p_ciphertext bytea,p_expires timestamptz)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
BEGIN
  IF p_id IS NULL OR p_key_id IS NULL OR p_key_id !~ '^[a-zA-Z0-9_-]{1,64}$'
    OR p_ciphertext IS NULL OR octet_length(p_ciphertext)<29 OR octet_length(p_ciphertext)>1024
    OR p_expires IS NULL OR p_expires<=clock_timestamp() THEN RETURN false; END IF;
  INSERT INTO public.email_delivery_jobs(id,key_id,ciphertext,expires_at) VALUES(p_id,p_key_id,p_ciphertext,p_expires);
  RETURN true;
END;
$$;

CREATE FUNCTION public.claim_email_delivery(p_lease_ms bigint,p_max_attempts integer)
RETURNS TABLE(job_id uuid,key_id text,ciphertext bytea,lease_token uuid,attempt integer,exhausted boolean,expires_at timestamptz,lease_until timestamptz)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
DECLARE item public.email_delivery_jobs%ROWTYPE; new_lease uuid; new_lease_until timestamptz;
BEGIN
  IF p_lease_ms IS NULL OR p_lease_ms<=0 OR p_lease_ms>86400000 OR p_max_attempts IS NULL OR p_max_attempts<=0
    THEN RAISE EXCEPTION 'invalid email worker configuration' USING ERRCODE='22023'; END IF;
  SELECT j.* INTO item FROM public.email_delivery_jobs j
    WHERE j.completed_at IS NULL AND j.failed_at IS NULL AND (j.available_at<=clock_timestamp() OR j.expires_at<=clock_timestamp())
      AND (j.lease_until IS NULL OR j.lease_until<=clock_timestamp())
    ORDER BY j.created_at,j.id FOR UPDATE SKIP LOCKED LIMIT 1;
  IF NOT FOUND THEN RETURN; END IF;
  IF item.expires_at<=clock_timestamp() OR item.attempts>=p_max_attempts THEN
    UPDATE public.email_delivery_jobs SET failed_at=clock_timestamp(),ciphertext=NULL,lease_token=NULL,lease_until=NULL WHERE id=item.id;
    RETURN QUERY SELECT item.id,item.key_id,NULL::bytea,NULL::uuid,item.attempts,true,item.expires_at,NULL::timestamptz; RETURN;
  END IF;
  new_lease:=pg_catalog.gen_random_uuid();
  UPDATE public.email_delivery_jobs SET attempts=item.attempts+1,lease_token=new_lease,
    lease_until=clock_timestamp()+(p_lease_ms * interval '1 millisecond') WHERE id=item.id RETURNING email_delivery_jobs.lease_until INTO new_lease_until;
  RETURN QUERY SELECT item.id,item.key_id,item.ciphertext,new_lease,item.attempts+1,false,item.expires_at,new_lease_until;
END;
$$;

CREATE FUNCTION public.ack_email_delivery(p_id uuid,p_lease uuid)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
BEGIN
  UPDATE public.email_delivery_jobs SET completed_at=clock_timestamp(),ciphertext=NULL,lease_token=NULL,lease_until=NULL
    WHERE id=p_id AND lease_token=p_lease AND completed_at IS NULL AND failed_at IS NULL;
  RETURN FOUND;
END;
$$;

CREATE FUNCTION public.fail_email_delivery(p_id uuid,p_lease uuid,p_delay_ms bigint,p_max_attempts integer)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog
AS $$
BEGIN
  IF p_delay_ms IS NULL OR p_delay_ms<=0 OR p_delay_ms>86400000 OR p_max_attempts IS NULL OR p_max_attempts<=0
    THEN RAISE EXCEPTION 'invalid email worker configuration' USING ERRCODE='22023'; END IF;
  UPDATE public.email_delivery_jobs SET lease_token=NULL,lease_until=NULL,
    available_at=clock_timestamp()+(p_delay_ms * interval '1 millisecond'),
    failed_at=CASE WHEN attempts>=p_max_attempts THEN clock_timestamp() ELSE NULL END,
    ciphertext=CASE WHEN attempts>=p_max_attempts THEN NULL ELSE ciphertext END
    WHERE id=p_id AND lease_token=p_lease AND completed_at IS NULL AND failed_at IS NULL;
  RETURN FOUND;
END;
$$;
REVOKE ALL ON FUNCTION public.enqueue_email_delivery(uuid,text,bytea,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.claim_email_delivery(bigint,integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.ack_email_delivery(uuid,uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.fail_email_delivery(uuid,uuid,bigint,integer) FROM PUBLIC;

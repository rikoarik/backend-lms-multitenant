-- Only the identity service may charge opaque, keyed bucket digests. Policies
-- are supplied by reviewed server configuration; this migration grants no role.
CREATE TABLE identity_attempt_buckets (
  bucket_hash text PRIMARY KEY CHECK (bucket_hash ~ '^[0-9a-f]{64}$'),
  attempts bigint NOT NULL CHECK (attempts > 0),
  expires_at timestamptz NOT NULL
);
CREATE INDEX identity_attempt_buckets_expiry ON identity_attempt_buckets(expires_at);
ALTER TABLE identity_attempt_buckets ENABLE ROW LEVEL SECURITY;

CREATE FUNCTION public.charge_identity_attempts(p_hashes text[],p_limits integer[],p_window_ms bigint[])
RETURNS TABLE(allowed boolean,retry_after_ms bigint)
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE n integer; i integer; rec record; item public.identity_attempt_buckets%ROWTYPE;
        now_at timestamptz; wait_ms bigint; denied boolean := false; max_wait bigint := 0;
BEGIN
  n:=cardinality(p_hashes);
  IF n IS NULL OR n=0 OR n>16 OR cardinality(p_limits) IS DISTINCT FROM n
    OR cardinality(p_window_ms) IS DISTINCT FROM n OR array_ndims(p_hashes)<>1
    OR array_ndims(p_limits)<>1 OR array_ndims(p_window_ms)<>1
    OR array_lower(p_hashes,1)<>1 OR array_lower(p_limits,1)<>1 OR array_lower(p_window_ms,1)<>1
  THEN RAISE EXCEPTION 'invalid attempt policy' USING ERRCODE='22023'; END IF;
  FOR i IN 1..n LOOP
    IF p_hashes[i] IS NULL OR p_hashes[i] !~ '^[0-9a-f]{64}$' OR p_limits[i] IS NULL
      OR p_limits[i]<=0 OR p_window_ms[i] IS NULL OR p_window_ms[i]<=0 OR p_window_ms[i]>31536000000
    THEN RAISE EXCEPTION 'invalid attempt policy' USING ERRCODE='22023'; END IF;
  END LOOP;
  IF (SELECT count(DISTINCT h) FROM unnest(p_hashes) h)<>n THEN
    RAISE EXCEPTION 'duplicate attempt bucket' USING ERRCODE='22023';
  END IF;
  -- Every caller locks in the same hash order to avoid inter-bucket deadlocks.
  FOR rec IN SELECT p_hashes[j] AS hash,p_limits[j] AS max_attempts,p_window_ms[j] AS window_ms
             FROM generate_subscripts(p_hashes,1) j ORDER BY p_hashes[j] LOOP
    now_at:=clock_timestamp();
    INSERT INTO public.identity_attempt_buckets(bucket_hash,attempts,expires_at)
      VALUES(rec.hash,1,now_at+(rec.window_ms * interval '1 millisecond'))
      ON CONFLICT (bucket_hash) DO UPDATE SET
        attempts=CASE WHEN public.identity_attempt_buckets.expires_at<=clock_timestamp() THEN 1
          ELSE LEAST(public.identity_attempt_buckets.attempts+1,2147483648::bigint) END,
        expires_at=CASE WHEN public.identity_attempt_buckets.expires_at<=clock_timestamp()
          THEN clock_timestamp()+(rec.window_ms * interval '1 millisecond')
          ELSE public.identity_attempt_buckets.expires_at END
      RETURNING * INTO item;
    IF item.attempts>rec.max_attempts THEN
      denied:=true;
      wait_ms:=GREATEST(1,ceil(extract(epoch FROM (item.expires_at-clock_timestamp()))*1000)::bigint);
      max_wait:=GREATEST(max_wait,wait_ms);
    END IF;
  END LOOP;
  RETURN QUERY SELECT NOT denied,max_wait;
END;
$$;
REVOKE ALL ON FUNCTION public.charge_identity_attempts(text[],integer[],bigint[]) FROM PUBLIC;

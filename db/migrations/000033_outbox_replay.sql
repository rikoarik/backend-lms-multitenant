-- Proof issuance is reserved for a trusted authorization adapter, separate
-- from relay and replay callers. No role grants are made in this migration.
CREATE TABLE outbox_replay_proofs (
  proof_hash text PRIMARY KEY CHECK (proof_hash ~ '^[0-9a-f]{64}$'),
  actor_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  event_id uuid NOT NULL REFERENCES outbox(event_id) ON DELETE CASCADE,
  session_hash text NOT NULL CHECK (session_hash ~ '^[0-9a-f]{64}$'),
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz
);
ALTER TABLE outbox_replay_proofs ENABLE ROW LEVEL SECURITY;

-- Audit has no direct runtime read/write policy. Retention is a separate policy.
CREATE TABLE outbox_replay_audit (
  id uuid PRIMARY KEY,
  actor_id uuid NOT NULL,
  tenant_id uuid,
  event_id uuid NOT NULL,
  reason text NOT NULL,
  correlation_id text NOT NULL,
  previous_attempts integer NOT NULL,
  previous_error_code text NOT NULL,
  occurred_at timestamptz NOT NULL
);
CREATE INDEX outbox_replay_audit_event ON outbox_replay_audit(event_id,occurred_at);
ALTER TABLE outbox_replay_audit ENABLE ROW LEVEL SECURITY;

CREATE FUNCTION public.lock_outbox_replay_session(p_actor uuid,p_session_hash text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE session_expiry timestamptz;
BEGIN
  SELECT s.expires_at INTO session_expiry FROM public.sessions s JOIN public.users u ON u.id=s.user_id
    WHERE u.id=p_actor AND u.email_verified=true AND u.deleted_at IS NULL
      AND s.refresh_token_hash=p_session_hash AND s.revoked_at IS NULL FOR SHARE OF u,s;
  RETURN FOUND AND session_expiry>clock_timestamp();
END;
$$;

CREATE FUNCTION public.record_outbox_replay_proof(p_actor uuid,p_event uuid,p_session_hash text,p_proof_hash text,p_expires timestamptz)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
BEGIN
  IF p_actor IS NULL OR p_event IS NULL OR p_session_hash IS NULL OR p_session_hash !~ '^[0-9a-f]{64}$'
    OR p_proof_hash IS NULL OR p_proof_hash !~ '^[0-9a-f]{64}$' OR p_expires IS NULL
    OR p_expires<=clock_timestamp() OR p_expires>clock_timestamp()+interval '1 hour' THEN RETURN false; END IF;
  IF NOT public.lock_outbox_replay_session(p_actor,p_session_hash) THEN RETURN false; END IF;
  INSERT INTO public.outbox_replay_proofs(proof_hash,actor_id,event_id,session_hash,expires_at)
    SELECT p_proof_hash,p_actor,o.event_id,p_session_hash,p_expires FROM public.outbox o
    WHERE o.event_id=p_event AND o.dead_lettered_at IS NOT NULL AND o.published_at IS NULL;
  RETURN FOUND;
END;
$$;

CREATE FUNCTION public.replay_dead_outbox_event(p_actor uuid,p_event uuid,p_session_hash text,p_proof_hash text,p_reason text,p_correlation text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE proof_expiry timestamptz; item public.outbox%ROWTYPE;
BEGIN
  IF p_actor IS NULL OR p_event IS NULL OR p_reason IS NULL OR length(btrim(p_reason))=0 OR length(p_reason)>500
    OR p_correlation IS NULL OR length(p_correlation)=0 OR length(p_correlation)>128 THEN RETURN false; END IF;
  IF NOT public.lock_outbox_replay_session(p_actor,p_session_hash) THEN RETURN false; END IF;
  SELECT expires_at INTO proof_expiry FROM public.outbox_replay_proofs
    WHERE proof_hash=p_proof_hash AND actor_id=p_actor AND event_id=p_event
      AND session_hash=p_session_hash AND consumed_at IS NULL FOR UPDATE;
  IF NOT FOUND OR proof_expiry<=clock_timestamp() THEN RETURN false; END IF;
  SELECT * INTO item FROM public.outbox WHERE event_id=p_event FOR UPDATE;
  IF NOT FOUND OR item.dead_lettered_at IS NULL OR item.published_at IS NOT NULL THEN RETURN false; END IF;
  IF proof_expiry<=clock_timestamp() OR NOT public.lock_outbox_replay_session(p_actor,p_session_hash) THEN RETURN false; END IF;
  UPDATE public.outbox_replay_proofs SET consumed_at=clock_timestamp() WHERE proof_hash=p_proof_hash;
  UPDATE public.outbox SET delivery_attempts=0,next_attempt_at=clock_timestamp(),lease_token=NULL,lease_until=NULL,
    dead_lettered_at=NULL,last_error_code='' WHERE event_id=p_event;
  INSERT INTO public.outbox_replay_audit(id,actor_id,tenant_id,event_id,reason,correlation_id,previous_attempts,previous_error_code,occurred_at)
    VALUES (pg_catalog.gen_random_uuid(),p_actor,item.tenant_id,p_event,btrim(p_reason),p_correlation,item.delivery_attempts,item.last_error_code,clock_timestamp());
  RETURN true;
END;
$$;

REVOKE ALL ON FUNCTION public.lock_outbox_replay_session(uuid,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.record_outbox_replay_proof(uuid,uuid,text,text,timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.replay_dead_outbox_event(uuid,uuid,text,text,text,text) FROM PUBLIC;

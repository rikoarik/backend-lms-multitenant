-- Actor-scoped retry records contain only request digests and the created
-- tenant identifier/slug. Retention and deletion are subject to policy review.
CREATE TABLE tenant_provisioning_requests (
  actor_id uuid NOT NULL REFERENCES users(id),
  key_hash text NOT NULL CHECK (key_hash ~ '^[0-9a-f]{64}$'),
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
  tenant_id uuid REFERENCES tenants(id),
  tenant_slug text,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (actor_id, key_hash),
  CHECK ((tenant_id IS NULL) = (tenant_slug IS NULL))
);
ALTER TABLE tenant_provisioning_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_provisioning_requests_actor_scope ON tenant_provisioning_requests
  USING (actor_id::text = NULLIF(current_setting('app.actor_id', true), ''))
  WITH CHECK (actor_id::text = NULLIF(current_setting('app.actor_id', true), ''));

-- Recheck and lock current membership and tenant state before returning a
-- saved result. Execute permission must be granted only to the provisioning role.
CREATE FUNCTION public.lock_provisioning_replay(p_actor uuid, p_tenant uuid)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog
AS $$
DECLARE authorized boolean;
BEGIN
  SELECT true INTO authorized FROM public.memberships m
  JOIN public.tenants t ON t.id=m.tenant_id
  WHERE m.user_id=p_actor AND m.tenant_id=p_tenant AND m.status='active'
    AND t.lifecycle IN ('trial', 'active', 'past_due')
  FOR SHARE OF m,t;
  RETURN COALESCE(authorized, false);
END;
$$;
REVOKE ALL ON FUNCTION public.lock_provisioning_replay(uuid,uuid) FROM PUBLIC;

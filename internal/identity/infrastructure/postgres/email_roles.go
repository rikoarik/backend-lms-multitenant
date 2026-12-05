package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type roleAccess struct {
	name                                      string
	privileged, direct                        bool
	issue, consume, enqueue, claim, ack, fail bool
}

func emailWorkerRole(ctx context.Context, pool *pgxpool.Pool) (roleAccess, error) {
	var r roleAccess
	err := pool.QueryRow(ctx, `SELECT current_user,
      EXISTS (SELECT 1 FROM pg_catalog.pg_roles x WHERE (x.rolsuper OR x.rolbypassrls) AND pg_has_role(current_user,x.oid,'MEMBER'))
        OR EXISTS (SELECT 1 FROM pg_catalog.pg_class c WHERE c.relrowsecurity AND pg_has_role(current_user,c.relowner,'MEMBER')),
      EXISTS (SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname='public' AND c.relname IN ('users','sessions','authentication_proofs','email_verification_challenges','email_verification_receipts','identity_attempt_buckets','email_delivery_jobs')
          AND (pg_has_role(current_user,c.relowner,'MEMBER') OR EXISTS (
            SELECT 1 FROM pg_catalog.pg_roles x WHERE pg_has_role(current_user,x.oid,'MEMBER')
              AND has_table_privilege(x.oid,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')))),
      has_function_privilege(current_user,'public.issue_email_challenge(text,text,timestamptz)','EXECUTE'),
      has_function_privilege(current_user,'public.consume_email_challenge(text)','EXECUTE'),
      has_function_privilege(current_user,'public.enqueue_email_delivery(uuid,text,bytea,timestamptz)','EXECUTE'),
      has_function_privilege(current_user,'public.claim_email_delivery(bigint,integer)','EXECUTE'),
      has_function_privilege(current_user,'public.ack_email_delivery(uuid,uuid)','EXECUTE'),
      has_function_privilege(current_user,'public.fail_email_delivery(uuid,uuid,bigint,integer)','EXECUTE')`).Scan(&r.name, &r.privileged, &r.direct, &r.issue, &r.consume, &r.enqueue, &r.claim, &r.ack, &r.fail)
	if err != nil {
		return roleAccess{}, errors.New("email worker role validation unavailable")
	}
	return r, nil
}

func canAssumeForbidden(ctx context.Context, pool *pgxpool.Pool, functions []string) (bool, error) {
	var found bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (
      SELECT 1 FROM pg_catalog.pg_roles r CROSS JOIN unnest($1::text[]) AS f(signature)
      WHERE pg_has_role(current_user,r.oid,'MEMBER') AND has_function_privilege(r.oid,f.signature,'EXECUTE'))`, functions).Scan(&found)
	if err != nil {
		return false, errors.New("email worker role validation unavailable")
	}
	return found, nil
}

func ValidateEmailWorkerRoles(ctx context.Context, queue, issuer *pgxpool.Pool) error {
	q, err := emailWorkerRole(ctx, queue)
	if err != nil {
		return err
	}
	i, err := emailWorkerRole(ctx, issuer)
	if err != nil {
		return err
	}
	if q.name == i.name || q.privileged || i.privileged || q.direct || i.direct || q.issue || q.consume || q.enqueue || !q.claim || !q.ack || !q.fail || !i.issue || i.consume || i.enqueue || i.claim || i.ack || i.fail {
		return errors.New("email worker roles are not isolated")
	}
	qAssume, err := canAssumeForbidden(ctx, queue, []string{"public.issue_email_challenge(text,text,timestamptz)", "public.consume_email_challenge(text)", "public.enqueue_email_delivery(uuid,text,bytea,timestamptz)", "public.confirm_verified_email(uuid,text,text)", "public.charge_identity_attempts(text[],integer[],bigint[])", "public.register_unverified_user(uuid,text,text,text)", "public.record_authentication_proof(uuid,bigint,text,timestamptz)", "public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz)", "public.read_password_authentication_snapshot(text)"})
	if err != nil {
		return err
	}
	iAssume, err := canAssumeForbidden(ctx, issuer, []string{"public.consume_email_challenge(text)", "public.enqueue_email_delivery(uuid,text,bytea,timestamptz)", "public.claim_email_delivery(bigint,integer)", "public.ack_email_delivery(uuid,uuid)", "public.fail_email_delivery(uuid,uuid,bigint,integer)", "public.confirm_verified_email(uuid,text,text)", "public.charge_identity_attempts(text[],integer[],bigint[])", "public.register_unverified_user(uuid,text,text,text)", "public.record_authentication_proof(uuid,bigint,text,timestamptz)", "public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz)", "public.read_password_authentication_snapshot(text)"})
	if err != nil {
		return err
	}
	if qAssume || iAssume {
		return errors.New("email worker roles are not isolated")
	}
	return nil
}

// ValidateEmailAPIRoles checks effective and assumable privileges for three
// separate API connections. It does not replace a complete grants review.
func ValidateEmailAPIRoles(ctx context.Context, writer, consumer, limiter *pgxpool.Pool) error {
	definitions := []struct {
		pool     *pgxpool.Pool
		required string
	}{
		{writer, "public.enqueue_email_delivery(uuid,text,bytea,timestamptz)"},
		{consumer, "public.consume_email_challenge(text)"},
		{limiter, "public.charge_identity_attempts(text[],integer[],bigint[])"},
	}
	all := []string{"public.enqueue_email_delivery(uuid,text,bytea,timestamptz)", "public.consume_email_challenge(text)", "public.charge_identity_attempts(text[],integer[],bigint[])", "public.issue_email_challenge(text,text,timestamptz)", "public.confirm_verified_email(uuid,text,text)", "public.claim_email_delivery(bigint,integer)", "public.ack_email_delivery(uuid,uuid)", "public.fail_email_delivery(uuid,uuid,bigint,integer)", "public.register_unverified_user(uuid,text,text,text)", "public.record_authentication_proof(uuid,bigint,text,timestamptz)", "public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz)", "public.read_password_authentication_snapshot(text)"}
	names := map[string]bool{}
	for _, d := range definitions {
		role, err := emailWorkerRole(ctx, d.pool)
		if err != nil {
			return err
		}
		if names[role.name] || role.privileged || role.direct {
			return errors.New("email API roles are not isolated")
		}
		names[role.name] = true
		var granted bool
		if err := d.pool.QueryRow(ctx, "SELECT has_function_privilege(current_user,$1,'EXECUTE')", d.required).Scan(&granted); err != nil || !granted {
			return errors.New("email API role lacks required privilege")
		}
		forbidden := make([]string, 0, len(all)-1)
		for _, fn := range all {
			if fn != d.required {
				forbidden = append(forbidden, fn)
			}
		}
		found, err := canAssumeForbidden(ctx, d.pool, forbidden)
		if err != nil {
			return err
		}
		if found {
			return errors.New("email API roles are not isolated")
		}
	}
	return nil
}

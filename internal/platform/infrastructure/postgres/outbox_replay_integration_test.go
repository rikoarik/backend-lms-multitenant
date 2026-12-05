//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	platform "github.com/dexotic/dexotic-lms/internal/platform/application"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type allowReplay struct{}

func (allowReplay) CheckReplay(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type testClock struct{}

func (testClock) Now() time.Time { return time.Now() }

func TestReplayProofIsolationAndAtomicity(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	makeRole := func(fn string) *pgxpool.Pool {
		t.Helper()
		name := "lms_replay_" + uuid.NewString()[:8]
		role := pgx.Identifier{name}.Sanitize()
		if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			admin.Exec(context.Background(), "DROP OWNED BY "+role)
			admin.Exec(context.Background(), "DROP ROLE "+role)
		})
		if fn != "" {
			if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+fn+" TO "+role); err != nil {
				t.Fatal(err)
			}
		}
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		u.User = url.User(name)
		pool, err := pgxpool.New(ctx, u.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	authority := makeRole("public.record_outbox_replay_proof(uuid,uuid,text,text,timestamptz)")
	operator := makeRole("public.replay_dead_outbox_event(uuid,uuid,text,text,text,text)")
	outsider := makeRole("")
	for _, pool := range []*pgxpool.Pool{operator, outsider} {
		if _, err := pool.Exec(ctx, "SELECT public.record_outbox_replay_proof(NULL,NULL,NULL,NULL,NULL)"); err == nil {
			t.Fatal("untrusted role can issue proof")
		}
	}
	for _, pool := range []*pgxpool.Pool{authority, outsider} {
		if _, err := pool.Exec(ctx, "SELECT public.replay_dead_outbox_event(NULL,NULL,NULL,NULL,NULL,NULL)"); err == nil {
			t.Fatal("untrusted role can replay")
		}
	}
	if _, err := operator.Exec(ctx, "SELECT * FROM public.outbox_replay_audit"); err == nil {
		t.Fatal("operator can read audit table directly")
	}
	actor, event := uuid.New(), uuid.New()
	token := uuid.NewString() + uuid.NewString()
	sessionDigest := sha256.Sum256([]byte(token))
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES($1,$2,true)", actor, actor.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DELETE FROM users WHERE id=$1", actor)
	if _, err := admin.Exec(ctx, "INSERT INTO sessions(user_id,refresh_token_hash,expires_at) VALUES($1,$2,now()+interval '1 hour')", actor, hex.EncodeToString(sessionDigest[:])); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO outbox(event_id,event_type,schema_version,aggregate_id,aggregate_version,dead_lettered_at,delivery_attempts,last_error_code) VALUES($1,'test',1,$2,1,now(),3,'delivery_failed')", event, event.String()); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DELETE FROM outbox WHERE event_id=$1", event)
	defer admin.Exec(context.Background(), "DELETE FROM outbox_replay_audit WHERE event_id=$1", event)
	verified := sessionctx.WithVerifiedToken(tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: actor, CorrelationID: "test-replay"}), token)
	auth, err := platform.NewReplayAuthorization(allowReplay{}, NewReplayProofRecorder(authority), testClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.Authorize(verified, actor, event)
	if err != nil {
		t.Fatal(err)
	}
	store := NewReplayStore(operator)
	if ok, err := store.Replay(sessionctx.WithVerifiedToken(verified, "wrong-session"), actor, event, proof, "retry", "test-replay"); err != nil || ok {
		t.Fatalf("wrong session: %v %v", ok, err)
	}
	if _, err := admin.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE user_id=$1", actor); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.Replay(verified, actor, event, proof, "retry", "test-replay"); err != nil || ok {
		t.Fatalf("revoked session: %v %v", ok, err)
	}
	if _, err := admin.Exec(ctx, "UPDATE sessions SET revoked_at=NULL WHERE user_id=$1", actor); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(proof))
	tx, err := operator.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var replayed bool
	if err := tx.QueryRow(ctx, "SELECT public.replay_dead_outbox_event($1,$2,$3,$4,'retry','test-replay')", actor, event, hex.EncodeToString(sessionDigest[:]), hex.EncodeToString(hash[:])).Scan(&replayed); err != nil || !replayed {
		t.Fatalf("transactional replay: %v %v", replayed, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var dead bool
	var audits int
	if err := admin.QueryRow(ctx, "SELECT dead_lettered_at IS NOT NULL FROM outbox WHERE event_id=$1", event).Scan(&dead); err != nil || !dead {
		t.Fatalf("rollback state: %v %v", dead, err)
	}
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM outbox_replay_audit WHERE event_id=$1", event).Scan(&audits); err != nil || audits != 0 {
		t.Fatalf("rollback audit: %d %v", audits, err)
	}
	if ok, err := store.Replay(verified, actor, event, proof, "retry", "test-replay"); err != nil || !ok {
		t.Fatalf("replay: %v %v", ok, err)
	}
	if ok, err := store.Replay(verified, actor, event, proof, "retry", "test-replay"); err != nil || ok {
		t.Fatalf("proof reuse: %v %v", ok, err)
	}
	var attempts, previous int
	var last, reason string
	if err := admin.QueryRow(ctx, "SELECT delivery_attempts,last_error_code,dead_lettered_at IS NULL FROM outbox WHERE event_id=$1", event).Scan(&attempts, &last, &dead); err != nil || attempts != 0 || last != "" || !dead {
		t.Fatalf("reset: %d %q %v %v", attempts, last, dead, err)
	}
	if err := admin.QueryRow(ctx, "SELECT previous_attempts,reason FROM outbox_replay_audit WHERE event_id=$1", event).Scan(&previous, &reason); err != nil || previous != 3 || reason != "retry" {
		t.Fatalf("audit: %d %q %v", previous, reason, err)
	}
}

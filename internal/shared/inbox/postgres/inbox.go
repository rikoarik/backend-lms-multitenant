// Package postgres provides transaction-bound consumer inbox registration.
package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
)

var (
	ErrScope         = errors.New("consumer tenant scope mismatch")
	ErrEventMismatch = errors.New("consumer event conflicts with prior event")
	ErrUnverifiable  = errors.New("prior consumer event cannot be verified")
)

// Register must run inside the same transaction as the consumer's database
// effect. If it returns false, the caller must not repeat that effect. Rollback
// must be used on failure; external side effects require a separate outbox.
// Only trusted, authenticated event transports may call this helper.
func Register(ctx context.Context, tx pgx.Tx, consumer string, event outbox.Event) (bool, error) {
	if tx == nil || consumer == "" || len(consumer) > 128 || consumer != strings.TrimSpace(consumer) {
		return false, errors.New("invalid consumer registration")
	}
	fingerprint, err := outbox.Fingerprint(event)
	if err != nil {
		return false, err
	}
	var current *string
	if err := tx.QueryRow(ctx, "SELECT current_setting('app.tenant_id',true)").Scan(&current); err != nil {
		return false, err
	}
	scope := ""
	if current != nil {
		scope = *current
	}
	if event.TenantID == nil {
		if scope != "" {
			return false, ErrScope
		}
	} else {
		wanted := event.TenantID.String()
		if scope != "" && scope != wanted {
			return false, ErrScope
		}
		if scope == "" {
			if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", wanted); err != nil {
				return false, err
			}
		}
	}
	var inserted bool
	if err := tx.QueryRow(ctx, "SELECT public.register_consumer_event($1,$2,$3,$4)", consumer, event.EventID, event.TenantID, fingerprint).Scan(&inserted); err != nil {
		return false, err
	}
	if inserted {
		return true, nil
	}
	var prior *string
	err = tx.QueryRow(ctx, "SELECT event_fingerprint FROM public.read_consumer_event($1,$2,$3)", consumer, event.EventID, event.TenantID).Scan(&prior)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrEventMismatch
	}
	if err != nil {
		return false, err
	}
	if prior == nil {
		return false, ErrUnverifiable
	}
	if *prior != fingerprint {
		return false, ErrEventMismatch
	}
	return false, nil
}

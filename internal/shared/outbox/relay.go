package outbox

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Relay drains unpublished outbox events. WP01 has no downstream consumer yet,
// so dispatch means: lock the batch, log a redacted summary and stamp
// published_at. Replacing the dispatch step with a real consumer is a later
// work package; the relay mechanics (at-least-once, SKIP LOCKED) are already
// correct.
type Relay struct {
	pool     *db.Pool
	interval time.Duration
	batch    int
	logger   *log.Logger
}

func NewRelay(pool *db.Pool, interval time.Duration, logger *log.Logger) *Relay {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Relay{pool: pool, interval: interval, batch: 50, logger: logger}
}

// Run drains until the context is cancelled.
func (r *Relay) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		if _, err := r.Drain(ctx); err != nil {
			r.logger.Printf("outbox relay drain failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Drain publishes one batch and returns how many events were dispatched.
func (r *Relay) Drain(ctx context.Context) (int, error) {
	dispatched := 0
	err := r.pool.Do(ctx, db.Scope{}, func(exec db.Executor) error {
		rows, err := exec.Query(ctx, `SELECT event_id, event_type, tenant_id, aggregate_id
			FROM outbox WHERE published_at IS NULL
			ORDER BY occurred_at LIMIT $1 FOR UPDATE SKIP LOCKED`, r.batch)
		if err != nil {
			return err
		}
		defer rows.Close()
		ids := make([]string, 0, r.batch)
		for rows.Next() {
			var id, eventType, aggregateID string
			var tenantID *string
			if err := rows.Scan(&id, &eventType, &tenantID, &aggregateID); err != nil {
				return err
			}
			ids = append(ids, id)
			r.logger.Printf("outbox dispatch eventType=%s aggregateId=%s tenantScoped=%v", eventType, aggregateID, tenantID != nil)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		tag, err := exec.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE event_id = ANY($1::uuid[])`, ids)
		if err != nil {
			return err
		}
		dispatched = int(tag.RowsAffected())
		return nil
	})
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return dispatched, err
}

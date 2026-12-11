package outbox

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Relay is disabled until a durable downstream dispatcher is configured.
// Events must not be acknowledged merely because they were logged.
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
	r.logger.Print("outbox dispatch unavailable; pending events will be retained")
	<-ctx.Done()
	return ctx.Err()
}

var ErrDispatcherUnavailable = errors.New("outbox dispatcher is not configured")

// Drain fails closed without changing pending events until delivery is implemented.
func (r *Relay) Drain(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return 0, ErrDispatcherUnavailable
}

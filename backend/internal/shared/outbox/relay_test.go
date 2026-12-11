package outbox

import (
	"context"
	"errors"
	"io"
	"log"
	"testing"
)

func TestDrainWithoutDispatcherFailsClosed(t *testing.T) {
	relay := NewRelay(nil, 0, log.New(io.Discard, "", 0))
	count, err := relay.Drain(context.Background())
	if count != 0 || !errors.Is(err, ErrDispatcherUnavailable) {
		t.Fatalf("Drain() = %d, %v; want no dispatch and unavailable error", count, err)
	}
}

func TestRunStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	relay := NewRelay(nil, 0, log.New(io.Discard, "", 0))
	if err := relay.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() = %v; want context cancellation", err)
	}
}

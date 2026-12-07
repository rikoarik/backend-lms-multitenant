package clock

import "time"

// Clock is an injectable time source. Production uses SystemClock;
// tests use FixedClock. Never use wall-clock math for authoritative
// business deadlines outside this abstraction.
type Clock interface {
	Now() time.Time
}

// SystemClock returns time.Now in UTC.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

// FixedClock returns a constant instant for deterministic tests/fixtures.
type FixedClock struct{ T time.Time }

func (f FixedClock) Now() time.Time { return f.T.UTC() }

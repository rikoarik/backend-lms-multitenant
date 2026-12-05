package outbox

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestFingerprintBindsPayloadAndNormalizesTime(t *testing.T) {
	event := Event{EventID: uuid.New(), EventType: "test", SchemaVersion: 1, AggregateID: "a", AggregateVer: 1, OccurredAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.FixedZone("local", 7*60*60)), Payload: map[string]any{"value": json.Number("9007199254740993"), "other": "x"}}
	first, err := Fingerprint(event)
	if err != nil {
		t.Fatal(err)
	}
	event.OccurredAt = event.OccurredAt.UTC()
	second, err := Fingerprint(event)
	if err != nil || first != second {
		t.Fatalf("time normalization mismatch error=%v", err)
	}
	event.Payload = map[string]any{"value": json.Number("9007199254740992"), "other": "x"}
	third, err := Fingerprint(event)
	if err != nil || first == third {
		t.Fatalf("changed payload accepted error=%v", err)
	}
	event.Payload = nil
	if _, err := Fingerprint(event); err == nil {
		t.Fatal("missing payload accepted")
	}
}

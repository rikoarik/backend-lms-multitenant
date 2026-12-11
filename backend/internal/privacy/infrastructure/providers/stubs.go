// Package providers holds the provisional WP14 provider stubs. Real backup
// storage, mail and push adapters fail closed until G1; nothing here asserts
// retention compliance or delivery.
package providers

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// StubExportJobSink is the deterministic export-job stub. It records no
// bytes and returns a stable reference so request execution can complete
// without touching other modules' tables.
type StubExportJobSink struct{}

// EnqueueExport returns a deterministic reference for the request.
func (StubExportJobSink) EnqueueExport(_ context.Context, tenantID, requestID uuid.UUID, kind string) (string, error) {
	return "export-" + tenantID.String()[:8] + "-" + requestID.String()[:8] + "-" + kind, nil
}

// StubAnonymizer is the deterministic anonymization stub. It performs no
// storage writes and never touches payment or entitlement history (BR-T07);
// a real adapter must keep excluding billing tables.
type StubAnonymizer struct{ Seen []uuid.UUID }

// AnonymizeUser records the call and reports success.
func (s *StubAnonymizer) AnonymizeUser(_ context.Context, _ uuid.UUID, userID uuid.UUID) error {
	s.Seen = append(s.Seen, userID)
	return nil
}

// FailClosedExportSink refuses export execution until a real adapter exists.
type FailClosedExportSink struct{}

// EnqueueExport fails closed so clients get an explicit retryable error.
func (FailClosedExportSink) EnqueueExport(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ string) (string, error) {
	return "", errUnavailable("the export job adapter is not configured")
}

// FailClosedAnonymizer refuses delete execution until G1 approves an adapter.
type FailClosedAnonymizer struct{}

// AnonymizeUser fails closed.
func (FailClosedAnonymizer) AnonymizeUser(_ context.Context, _ uuid.UUID, _ uuid.UUID) error {
	return errUnavailable("the anonymizer adapter is not configured")
}

// FailClosedBackupStore refuses backup reads and writes until G3/OPS-01.
type FailClosedBackupStore struct{}

// ReadArtifact fails closed.
func (FailClosedBackupStore) ReadArtifact(_ context.Context, _ string) ([]byte, error) {
	return nil, errUnavailable("the backup store is not configured")
}

// FailClosedDelivery refuses mail/push delivery until G1.
type FailClosedDelivery struct{}

// Send fails closed.
func (FailClosedDelivery) Send(_ context.Context, _ string, _ string) error {
	return errUnavailable("the delivery provider is not configured")
}

func errUnavailable(msg string) error { return apperror.New(apperror.CodeUnavailable, msg) }

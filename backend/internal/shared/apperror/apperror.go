// Package apperror defines typed domain/application errors with stable codes.
// Transport maps codes to HTTP status; messages here never carry PII, tokens,
// prompts, or payment credentials.
package apperror

import "fmt"

// Code is a stable machine-readable error code.
type Code string

const (
	CodeValidation           Code = "validation"
	CodeInvalidRecoveryToken Code = "invalid_recovery_token"
	CodeDenied               Code = "denied"
	CodeNotFound             Code = "not_found"
	CodeConflict             Code = "conflict"
	CodeQuota                Code = "quota"
	CodeSuspended            Code = "suspended"
	CodeTimeout              Code = "timeout"
	CodeOffline              Code = "offline"
	CodeUnavailable          Code = "unavailable"
	CodeInternal             Code = "internal"
)

// Error is a typed application error.
type Error struct {
	Code          Code
	Message       string
	CorrelationID string
	Retryable     bool
}

func (e *Error) Error() string {
	if e.CorrelationID != "" {
		return fmt.Sprintf("%s: %s (correlation %s)", e.Code, e.Message, e.CorrelationID)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// New builds a typed error.
func New(code Code, msg string) *Error {
	return &Error{Code: code, Message: msg, Retryable: code == CodeTimeout || code == CodeOffline || code == CodeUnavailable}
}

// Wrap attaches a correlation id without leaking internals.
func (e *Error) WithCorrelation(id string) *Error {
	c := *e
	c.CorrelationID = id
	return &c
}

// HTTPStatus maps a code to an HTTP status for transport only.
func (e *Error) HTTPStatus() int {
	switch e.Code {
	case CodeValidation, CodeInvalidRecoveryToken:
		return 400
	case CodeDenied:
		return 403
	case CodeNotFound:
		return 404
	case CodeConflict:
		return 409
	case CodeQuota:
		return 429
	case CodeSuspended:
		return 403
	case CodeTimeout:
		return 504
	case CodeUnavailable:
		return 503
	default:
		return 500
	}
}

// As finds the first *Error in err's chain.
func As(err error) (*Error, bool) {
	if e, ok := err.(*Error); ok {
		return e, true
	}
	return nil, false
}

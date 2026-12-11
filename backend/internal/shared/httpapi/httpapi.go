// Package httpapi provides the HTTP envelope for the Go API.
// REST JSON under /api/v1. Typed errors map to status codes; success payloads
// are explicit. Never leak PII, tokens, prompts, or payment credentials.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// MaxBodyBytes caps request bodies at 1 MiB.
const MaxBodyBytes = 1 << 20

// Envelope is the success envelope.
type Envelope[T any] struct {
	Data        T      `json:"data"`
	Correlation string `json:"correlationId"`
}

// ErrorBody is the error envelope.
type ErrorBody struct {
	Error struct {
		Code        string `json:"code"`
		Message     string `json:"message"`
		Correlation string `json:"correlationId,omitempty"`
		Retryable   bool   `json:"retryable"`
	} `json:"error"`
}

func correlation(r *http.Request) string {
	if v := r.Header.Get("X-Correlation-ID"); v != "" {
		return v
	}
	return uuid.NewString()
}

// WriteJSON writes a success envelope with a single correlation id shared by
// the body and the response header.
func WriteJSON[T any](w http.ResponseWriter, r *http.Request, status int, data T) {
	corr := correlation(r)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Correlation-ID", corr)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope[T]{Data: data, Correlation: corr})
}

// WriteNoContent writes an empty success response.
func WriteNoContent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Correlation-ID", correlation(r))
	w.WriteHeader(http.StatusNoContent)
}

// WriteError writes a typed error envelope. Unknown errors become internal
// with a generic message (no stack or internals leak).
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	corr := correlation(r)
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		appErr = apperror.New(apperror.CodeInternal, "internal error")
	}
	if appErr.CorrelationID == "" {
		appErr = appErr.WithCorrelation(corr)
	}
	body := ErrorBody{}
	body.Error.Code = string(appErr.Code)
	body.Error.Message = appErr.Message
	body.Error.Correlation = appErr.CorrelationID
	body.Error.Retryable = appErr.Retryable
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Correlation-ID", corr)
	w.WriteHeader(appErr.HTTPStatus())
	_ = json.NewEncoder(w).Encode(body)
}

// DecodeJSON strictly decodes a single JSON object, rejecting unknown fields
// and oversized bodies. Malformed input maps to a 400 validation error.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperror.New(apperror.CodeValidation, "invalid JSON body")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperror.New(apperror.CodeValidation, "body must contain a single JSON object")
	}
	return nil
}

// Health is the /healthz payload.
type Health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

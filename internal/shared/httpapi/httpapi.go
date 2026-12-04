// Package httpapi provides the HTTP envelope for the Go API.
// REST JSON under /api/v1. Typed errors map to status codes; success payloads
// are explicit. Never leak PII, tokens, prompts, or payment credentials.
package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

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
	if scope, ok := tenantctx.FromContext(r.Context()); ok && scope.CorrelationID != "" {
		return scope.CorrelationID
	}
	if id := middleware.GetReqID(r.Context()); id != "" {
		return id
	}
	if v := r.Header.Get("X-Correlation-ID"); v != "" {
		return v
	}
	return uuid.NewString()
}

// WriteJSON writes a success envelope.
func WriteJSON[T any](w http.ResponseWriter, r *http.Request, status int, data T) {
	corr := correlation(r)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Correlation-ID", corr)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope[T]{Data: data, Correlation: corr})
}

// WriteError writes a typed error envelope. Unknown errors become internal
// with a generic message (no stack/ internals leak).
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	corr := correlation(r)
	appErr, ok := apperror.As(err)
	if !ok {
		appErr = apperror.New(apperror.CodeInternal, "internal error").WithCorrelation(corr)
	} else if appErr.CorrelationID == "" {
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

// Health is the /healthz payload.
type Health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

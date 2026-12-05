package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

type EmailVerification interface {
	Request(context.Context, string, string) error
	Confirm(context.Context, string, string) error
}
type VerificationAttemptLimiter interface {
	Charge(context.Context, []application.AttemptRule) (bool, time.Duration, error)
}

// VerificationNetwork must obtain the client identity from an explicitly
// trusted edge; client-provided forwarding headers are not authoritative.
type VerificationNetwork interface {
	ResolveNetwork(*http.Request) (string, error)
}

// VerificationFailureObserver records a fixed, non-sensitive failure count.
type VerificationFailureObserver interface {
	VerificationRequestFailed(context.Context)
	RegistrationFailed(context.Context)
}

type EmailVerificationHandler struct {
	service  EmailVerification
	limiter  VerificationAttemptLimiter
	network  VerificationNetwork
	observer VerificationFailureObserver
	ingress  application.AttemptPolicy
}

// NewEmailVerificationHandler constructs an unmounted provisional handler.
// A reviewed contract, edge, sender and policy are required before mounting.
func NewEmailVerificationHandler(service EmailVerification, limiter VerificationAttemptLimiter, network VerificationNetwork, observer VerificationFailureObserver, ingress application.AttemptPolicy) (*EmailVerificationHandler, error) {
	if service == nil || limiter == nil || network == nil || observer == nil || ingress.Limit <= 0 || ingress.Window < time.Millisecond || ingress.Window > 365*24*time.Hour || ingress.Window%time.Millisecond != 0 {
		return nil, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	return &EmailVerificationHandler{service: service, limiter: limiter, network: network, observer: observer, ingress: ingress}, nil
}

func (h *EmailVerificationHandler) Request(w http.ResponseWriter, r *http.Request) {
	network, ok := h.prepare(w, r)
	if !ok {
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if !decodeVerificationJSON(w, r, &body) {
		return
	}
	if err := domain.ValidateEmail(strings.ToLower(strings.TrimSpace(body.Email))); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	err := h.service.Request(r.Context(), body.Email, network)
	if err != nil {
		var limit *application.AttemptLimitError
		// Never reveal whether a particular address was throttled or a sender
		// failed; the shared ingress limit remains visible independently.
		if !errors.As(err, &limit) {
			h.observer.VerificationRequestFailed(r.Context())
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *EmailVerificationHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	network, ok := h.prepare(w, r)
	if !ok {
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if !decodeVerificationJSON(w, r, &body) {
		return
	}
	if err := h.service.Confirm(r.Context(), body.Token, network); err != nil {
		var limit *application.AttemptLimitError
		if errors.As(err, &limit) {
			writeVerificationLimit(w, r, limit.RetryAfter)
			return
		}
		if appErr, ok := apperror.As(err); ok && (appErr.Code == apperror.CodeDenied || appErr.Code == apperror.CodeValidation) {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "email verification denied"))
			return
		}
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "email verification unavailable"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *EmailVerificationHandler) prepare(w http.ResponseWriter, r *http.Request) (string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return "", false
	}
	network, err := h.network.ResolveNetwork(r)
	if err != nil || network == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "email verification unavailable"))
		return "", false
	}
	allowed, wait, err := h.limiter.Charge(r.Context(), []application.AttemptRule{{Namespace: "email-verification-ingress", Subject: network, Limit: h.ingress.Limit, Window: h.ingress.Window}})
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "email verification unavailable"))
		return "", false
	}
	if !allowed {
		writeVerificationLimit(w, r, wait)
		return "", false
	}
	return network, true
}

func decodeVerificationJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return false
	}
	return true
}

func writeVerificationLimit(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	seconds := int64(wait / time.Second)
	if wait%time.Second != 0 {
		seconds++
	}
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
	httpapi.WriteError(w, r, apperror.New(apperror.CodeQuota, "too many attempts"))
}

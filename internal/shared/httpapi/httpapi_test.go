package httpapi

import (
	"encoding/json"
	"fmt"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteJSONUsesSameCorrelationID(t *testing.T) {
	for _, incoming := range []string{"", "request-id"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if incoming != "" {
			req.Header.Set("X-Correlation-ID", incoming)
		}
		response := httptest.NewRecorder()
		WriteJSON(response, req, http.StatusOK, Health{Status: "ok"})
		var body Envelope[Health]
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		header := response.Header().Get("X-Correlation-ID")
		if header == "" || header != body.Correlation {
			t.Fatalf("header correlation = %q, body = %q", header, body.Correlation)
		}
		if incoming != "" && header != incoming {
			t.Fatalf("correlation = %q, want %q", header, incoming)
		}
	}
}

func TestWriteErrorUnwrapsTypedErrors(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	WriteError(response, req, fmt.Errorf("operation: %w", apperror.New(apperror.CodeDenied, "denied")))
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d", response.Code)
	}
}

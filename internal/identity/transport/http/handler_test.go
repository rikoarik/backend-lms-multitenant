package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMalformedIdentityRequestsReturnValidationError(t *testing.T) {
	handler := NewHandler(nil)
	for _, call := range []func(http.ResponseWriter, *http.Request){handler.Register, handler.Login} {
		response := httptest.NewRecorder()
		call(response, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", response.Code)
		}
	}
}

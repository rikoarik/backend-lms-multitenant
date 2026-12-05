package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMalformedIdentityRequestsReturnValidationError(t *testing.T) {
	handler := NewHandler(nil)
	for _, call := range []func(http.ResponseWriter, *http.Request){handler.Login} {
		response := httptest.NewRecorder()
		call(response, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{")))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", response.Code)
		}
	}
}

func TestLegacyPasswordLoginDoesNotClaimSession(t *testing.T) {
	handler := NewHandler(nil)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"email":"user@example.org","password":"not-a-real-password"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.Login(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", response.Code)
	}
}

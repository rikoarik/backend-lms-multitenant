package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

func TestWriteErrorMapsTypedCodes(t *testing.T) {
	cases := map[apperror.Code]int{
		apperror.CodeValidation: 400,
		apperror.CodeDenied:     403,
		apperror.CodeNotFound:   404,
		apperror.CodeConflict:   409,
		apperror.CodeInternal:   500,
	}
	for code, want := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
		WriteError(rec, req, apperror.New(code, "message"))
		if rec.Code != want {
			t.Errorf("code %q mapped to %d, want %d", code, rec.Code, want)
		}
		if got := rec.Header().Get("X-Correlation-ID"); got == "" {
			t.Errorf("code %q response is missing a correlation id", code)
		}
		var body ErrorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("code %q body is not JSON: %v", code, err)
		}
		if body.Error.Code != string(code) {
			t.Errorf("body code = %q, want %q", body.Error.Code, code)
		}
	}
}

func TestWriteErrorHidesUnknownInternals(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
	WriteError(rec, req, errBoom{})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "boom-secret") {
		t.Fatal("internal error text leaked to the client")
	}
}

type errBoom struct{}

func (errBoom) Error() string { return "boom-secret stack trace" }

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/x", strings.NewReader(`{"email":"a@b.co","admin":true}`))
	var dst struct {
		Email string `json:"email"`
	}
	err := DecodeJSON(rec, req, &dst)
	if err == nil {
		t.Fatal("DecodeJSON accepted an unknown field")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeValidation {
		t.Fatalf("DecodeJSON error = %v, want validation", err)
	}
}

func TestDecodeJSONRejectsTrailingDocument(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/x", strings.NewReader(`{"email":"a@b.co"}{"email":"c@d.co"}`))
	var dst struct {
		Email string `json:"email"`
	}
	if err := DecodeJSON(rec, req, &dst); err == nil {
		t.Fatal("DecodeJSON accepted two JSON objects")
	}
}

func TestWriteJSONSharesCorrelation(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
	req.Header.Set("X-Correlation-ID", "corr-1")
	WriteJSON(rec, req, http.StatusOK, map[string]string{"status": "ok"})
	if got := rec.Header().Get("X-Correlation-ID"); got != "corr-1" {
		t.Fatalf("header correlation = %q, want corr-1", got)
	}
	var body struct {
		Correlation string `json:"correlationId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body.Correlation != "corr-1" {
		t.Fatalf("body correlation = %q, want corr-1", body.Correlation)
	}
}

package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestUnverifiedActorCannotMutateTenant(t *testing.T) {
	handler := NewHandler(nil)
	for _, test := range []struct {
		name string
		path string
		call func(http.ResponseWriter, *http.Request)
		want int
	}{
		{name: "provision", path: "/tenants/provision", call: handler.Provision, want: http.StatusForbidden},
		{name: "invite", path: "/tenants/tenant/invites", call: handler.Invite, want: http.StatusServiceUnavailable},
		{name: "accept", path: "/invitations/accept", call: handler.AcceptInvitation, want: http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader("{}"))
			request.Header.Set("X-Actor-ID", uuid.NewString())
			recorder := httptest.NewRecorder()
			test.call(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}

type slugRepoStub struct {
	application.TenantRepo
	exists bool
	err    error
}

func (s slugRepoStub) SlugExists(context.Context, string) (bool, error) {
	return s.exists, s.err
}

func TestCheckSlugContract(t *testing.T) {
	for _, tc := range []struct {
		name, body, status string
		exists             bool
		err                error
		code               int
	}{
		{"available", `{"slug":"example"}`, "available", false, nil, 200},
		{"taken", `{"slug":"example"}`, "taken", true, nil, 200},
		{"reserved", `{"slug":"admin"}`, "reserved", false, nil, 200},
		{"invalid", `{"slug":"a"}`, "invalid", false, nil, 200},
		{"malformed", `{`, "", false, nil, 400},
		{"database error", `{"slug":"example"}`, "", false, errors.New("database failure"), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := application.NewTenantService(slugRepoStub{exists: tc.exists, err: tc.err}, nil, nil, nil, nil, nil, nil)
			handler := NewHandler(svc)
			router := chi.NewRouter()
			handler.Route(router)
			req := httptest.NewRequest(http.MethodPost, "/tenants/check-slug", strings.NewReader(tc.body))
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != tc.code {
				t.Fatalf("status = %d, want %d", resp.Code, tc.code)
			}
			if tc.status != "" {
				var body struct {
					Status  string `json:"status"`
					Slug    string `json:"slug"`
					Message string `json:"message"`
				}
				if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Status != tc.status || body.Slug == "" || body.Message == "" {
					t.Fatalf("body = %+v", body)
				}
			}
		})
	}
}

//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	heApp "github.com/dexotic/dexotic-lms/backend/internal/highered/application"
	heDomain "github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
	hePostgres "github.com/dexotic/dexotic-lms/backend/internal/highered/infrastructure/postgres"
	heHTTP "github.com/dexotic/dexotic-lms/backend/internal/highered/transport/http"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	tenancyApp "github.com/dexotic/dexotic-lms/backend/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
	tenancyPostgres "github.com/dexotic/dexotic-lms/backend/internal/tenancy/infrastructure/postgres"
)

type offeringsWorkspaceAccessor struct{ tenancy *tenancyApp.TenantService }

func (a offeringsWorkspaceAccessor) WorkspaceAccess(
	ctx context.Context, actor authn.Actor, slug string,
) (heApp.WorkspaceAccess, error) {
	tenant, member, err := a.tenancy.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return heApp.WorkspaceAccess{}, err
	}
	return heApp.WorkspaceAccess{
		TenantID: tenant.ID, TenantSlug: tenant.Slug, TenantName: tenant.Name,
		Preset: string(tenant.Preset), Lifecycle: string(tenant.Lifecycle), Role: member.Role,
	}, nil
}

type offeringsLearningGate struct{ tenantID uuid.UUID }

func (g offeringsLearningGate) LearningEnabled(_ context.Context, _, tenantID uuid.UUID) (bool, error) {
	return g.tenantID == tenantID, nil
}

func TestSemesterOfferingsAuthorizationAndScope(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn(), 0)
	if err != nil {
		t.Skipf("integration database unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	raw := pool.Inner()
	ensureAppRole(ctx, raw, t)

	suffix := uuid.NewString()[:8]
	slug := "he-offerings-" + suffix
	tenant := createTenant(t, ctx, raw, slug)
	foreign := createTenant(t, ctx, raw, "he-foreign-"+suffix)
	var userIDs []uuid.UUID
	t.Cleanup(func() {
		if _, err := raw.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1, $2)`, tenant, foreign); err != nil {
			t.Errorf("cleanup tenants: %v", err)
		}
		if _, err := raw.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, userIDs); err != nil {
			t.Errorf("cleanup users: %v", err)
		}
	})

	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := raw.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed fixture: %v", err)
		}
	}
	newMember := func(tenantID uuid.UUID, role string, status tenancyDomain.MembershipStatus) uuid.UUID {
		id := uuid.New()
		userIDs = append(userIDs, id)
		exec(`INSERT INTO users(id,email,display_name,password_hash,email_verified)
			VALUES ($1,$2,'Section fixture','x',true)`, id, id.String()+"@example.com")
		exec(`INSERT INTO memberships(tenant_id,user_id,role,status) VALUES ($1,$2,$3,$4)`, tenantID, id, role, status)
		return id
	}
	owner := newMember(tenant, heDomain.RoleOwner, tenancyDomain.MembershipActive)
	admin := newMember(tenant, heDomain.RoleAdmin, tenancyDomain.MembershipActive)
	branchAdmin := newMember(tenant, heDomain.RoleBranchAdmin, tenancyDomain.MembershipActive)
	lecturer := newMember(tenant, heDomain.RoleInstructor, tenancyDomain.MembershipActive)
	learner := newMember(tenant, heDomain.RoleLearner, tenancyDomain.MembershipActive)
	revoked := newMember(tenant, heDomain.RoleAdmin, tenancyDomain.MembershipRevoked)
	foreignOwner := newMember(foreign, heDomain.RoleOwner, tenancyDomain.MembershipActive)

	newProgram := func(tenantID uuid.UUID) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO he_programs(id,tenant_id,code,name) VALUES ($1,$2,'CSC','Computing')`, id, tenantID)
		return id
	}
	newSemester := func(tenantID, programID uuid.UUID, code string) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO he_semesters(id,tenant_id,program_id,code,name,starts_at,ends_at,max_sks)
			VALUES ($1,$2,$3,$4,'Semester fixture','2026-08-01','2026-12-20',24)`, id, tenantID, programID, code)
		return id
	}
	newOffering := func(tenantID, programID, semesterID uuid.UUID, lecturerID *uuid.UUID) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO he_offerings(id,tenant_id,semester_id,program_id,lecturer_user_id,code,title,sks,capacity)
			VALUES ($1,$2,$3,$4,$5,'CSC101','Algorithms',4,35)`, id, tenantID, semesterID, programID, lecturerID)
		return id
	}
	program := newProgram(tenant)
	semester := newSemester(tenant, program, "2026-1")
	empty := newSemester(tenant, program, "2026-2")
	other := newSemester(tenant, program, "2026-3")
	offering := newOffering(tenant, program, semester, &lecturer)
	newOffering(tenant, program, other, nil)
	foreignProgram := newProgram(foreign)
	foreignSemester := newSemester(foreign, foreignProgram, "2026-1")
	newOffering(foreign, foreignProgram, foreignSemester, nil)

	workspaces := offeringsWorkspaceAccessor{tenancyApp.NewTenantService(tenancyPostgres.NewFactory(), pool, nil, nil)}
	serve := func(actorID uuid.UUID, semesterParam string, learningEnabled bool) *httptest.ResponseRecorder {
		var gate offeringsLearningGate
		if learningEnabled {
			gate.tenantID = tenant
		}
		svc := heApp.NewService(hePostgres.NewFactory(), pool, nil, gate)
		router := chi.NewRouter()
		heHTTP.NewHandler(svc, workspaces).TenantRoutes(router)
		path := "/tenants/" + slug + "/higher-education/semesters/" + semesterParam + "/offerings"
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if actorID != uuid.Nil {
			req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{UserID: actorID}))
		}
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}

	for _, tc := range []struct {
		name       string
		actorID    uuid.UUID
		semester   string
		learning   bool
		wantStatus int
		populated  bool
	}{
		{"owner", owner, semester.String(), true, http.StatusOK, true},
		{"admin", admin, semester.String(), true, http.StatusOK, true},
		{"empty semester", owner, empty.String(), true, http.StatusOK, false},
		{"branch admin", branchAdmin, semester.String(), true, http.StatusForbidden, false},
		{"assigned instructor", lecturer, semester.String(), true, http.StatusForbidden, false},
		{"learner", learner, semester.String(), true, http.StatusForbidden, false},
		{"unauthenticated", uuid.Nil, semester.String(), true, http.StatusForbidden, false},
		{"revoked admin", revoked, semester.String(), true, http.StatusForbidden, false},
		{"non-member owner", foreignOwner, semester.String(), true, http.StatusNotFound, false},
		{"disabled Learning", admin, semester.String(), false, http.StatusForbidden, false},
		{"foreign semester", owner, foreignSemester.String(), true, http.StatusNotFound, false},
		{"unknown semester", owner, uuid.NewString(), true, http.StatusNotFound, false},
		{"invalid semester", owner, "not-a-uuid", true, http.StatusBadRequest, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := serve(tc.actorID, tc.semester, tc.learning)
			if resp.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d: %s", resp.Code, tc.wantStatus, resp.Body)
			}
			var envelope struct {
				Data *struct {
					SemesterID string `json:"semesterId"`
					Offerings  []struct {
						ID             uuid.UUID `json:"id"`
						Code           string    `json:"code"`
						SKS            int       `json:"sks"`
						LecturerUserID uuid.UUID `json:"lecturerUserId"`
						Capacity       int       `json:"capacity"`
					} `json:"offerings"`
				} `json:"data"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if tc.wantStatus != http.StatusOK {
				if envelope.Data != nil {
					t.Fatalf("error response included section data: %s", resp.Body)
				}
				return
			}
			data := envelope.Data
			if data == nil || data.SemesterID != tc.semester || data.Offerings == nil {
				t.Fatalf("missing scoped offering list: %s", resp.Body)
			}
			if !tc.populated {
				if len(data.Offerings) != 0 {
					t.Fatalf("empty semester returned offering data: %s", resp.Body)
				}
				return
			}
			if len(data.Offerings) != 1 {
				t.Fatalf("expected just the selected semester's offering: %s", resp.Body)
			}
			row := data.Offerings[0]
			if row.ID != offering || row.Code != "CSC101" || row.SKS != 4 ||
				row.LecturerUserID != lecturer || row.Capacity != 35 {
				t.Fatalf("unexpected offering metadata: %s", resp.Body)
			}
		})
	}
}

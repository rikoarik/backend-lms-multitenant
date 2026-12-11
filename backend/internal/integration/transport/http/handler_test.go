package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	integrationApp "github.com/dexotic/dexotic-lms/backend/internal/integration/application"
	integrationDomain "github.com/dexotic/dexotic-lms/backend/internal/integration/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

var (
	testTenantID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	testUserID   = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	testSlug     = "acme"
	fixedNow     = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return fixedNow }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}

type fakeGate struct{ on bool }

func (g fakeGate) Enabled(_ context.Context, _, _ uuid.UUID) (bool, error) { return g.on, nil }

type memStore struct {
	creds     map[string]*integrationDomain.ServiceCredential
	endpoints map[string]*integrationDomain.WebhookEndpoint
	deliver   map[string]*integrationDomain.WebhookDelivery
	jobs      map[string]*integrationDomain.CSVJob
	rows      map[string][]integrationDomain.CSVJobRow
	rules     map[string]*integrationDomain.AutomationRule
	runs      map[string]*integrationDomain.AutomationRun
	notified  int
	applied   int
}

func newMemStore() *memStore {
	return &memStore{
		creds:     map[string]*integrationDomain.ServiceCredential{},
		endpoints: map[string]*integrationDomain.WebhookEndpoint{},
		deliver:   map[string]*integrationDomain.WebhookDelivery{},
		jobs:      map[string]*integrationDomain.CSVJob{},
		rows:      map[string][]integrationDomain.CSVJobRow{},
		rules:     map[string]*integrationDomain.AutomationRule{},
		runs:      map[string]*integrationDomain.AutomationRun{},
	}
}

type memRepos struct{ s *memStore }

func (r memRepos) Credentials() integrationApp.CredentialRepo { return memCreds{r.s} }
func (r memRepos) Webhooks() integrationApp.WebhookRepo       { return memWebhooks{r.s} }
func (r memRepos) CSV() integrationApp.CSVRepo                { return memCSV{r.s} }
func (r memRepos) Automations() integrationApp.AutomationRepo { return memAuto{r.s} }

type memFactory struct{ s *memStore }

func (f memFactory) For(_ db.Executor) integrationApp.Repos { return memRepos{f.s} }

type memCreds struct{ s *memStore }

func (r memCreds) Insert(_ context.Context, c *integrationDomain.ServiceCredential) error {
	for _, existing := range r.s.creds {
		if existing.TenantID == c.TenantID && existing.IdempotencyKey == c.IdempotencyKey {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	cp := *c
	cp.Scopes = append([]string(nil), c.Scopes...)
	r.s.creds[c.ID.String()] = &cp
	return nil
}

func (r memCreds) FindByIdempotency(_ context.Context, tenantID uuid.UUID, key string) (*integrationDomain.ServiceCredential, error) {
	for _, c := range r.s.creds {
		if c.TenantID == tenantID && c.IdempotencyKey == key {
			cp := *c
			return &cp, nil
		}
	}
	return nil, nil
}

func (r memCreds) List(_ context.Context, tenantID uuid.UUID) ([]integrationDomain.ServiceCredential, error) {
	out := []integrationDomain.ServiceCredential{}
	for _, c := range r.s.creds {
		if c.TenantID == tenantID {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (r memCreds) Get(_ context.Context, tenantID, id uuid.UUID) (*integrationDomain.ServiceCredential, error) {
	c, ok := r.s.creds[id.String()]
	if !ok || c.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "credential not found")
	}
	cp := *c
	return &cp, nil
}

func (r memCreds) Revoke(_ context.Context, tenantID, id uuid.UUID, at time.Time) error {
	c, ok := r.s.creds[id.String()]
	if !ok || c.TenantID != tenantID {
		return apperror.New(apperror.CodeNotFound, "credential not found")
	}
	if c.Revoked() {
		return apperror.New(apperror.CodeConflict, "credential is already revoked")
	}
	c.RevokedAt = &at
	return nil
}

type memWebhooks struct{ s *memStore }

func (r memWebhooks) InsertEndpoint(_ context.Context, e *integrationDomain.WebhookEndpoint) error {
	r.s.endpoints[e.ID.String()] = e
	return nil
}

func (r memWebhooks) FindEndpointByIdempotency(_ context.Context, tenantID uuid.UUID, key string) (*integrationDomain.WebhookEndpoint, error) {
	for _, e := range r.s.endpoints {
		if e.TenantID == tenantID && e.IdempotencyKey == key {
			cp := *e
			return &cp, nil
		}
	}
	return nil, nil
}

func (r memWebhooks) ListEndpoints(_ context.Context, tenantID uuid.UUID) ([]integrationDomain.WebhookEndpoint, error) {
	out := []integrationDomain.WebhookEndpoint{}
	for _, e := range r.s.endpoints {
		if e.TenantID == tenantID {
			out = append(out, *e)
		}
	}
	return out, nil
}

func (r memWebhooks) GetEndpoint(_ context.Context, tenantID, id uuid.UUID) (*integrationDomain.WebhookEndpoint, error) {
	e, ok := r.s.endpoints[id.String()]
	if !ok || e.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "webhook endpoint not found")
	}
	cp := *e
	return &cp, nil
}

func (r memWebhooks) UpdateEndpoint(_ context.Context, e *integrationDomain.WebhookEndpoint) error {
	cur, ok := r.s.endpoints[e.ID.String()]
	if !ok || cur.TenantID != e.TenantID {
		return apperror.New(apperror.CodeNotFound, "webhook endpoint not found")
	}
	*cur = *e
	return nil
}

func (r memWebhooks) InsertDelivery(_ context.Context, d *integrationDomain.WebhookDelivery) (bool, error) {
	for _, existing := range r.s.deliver {
		if existing.TenantID == d.TenantID &&
			(existing.IdempotencyKey == d.IdempotencyKey ||
				(existing.EndpointID == d.EndpointID && existing.EventID == d.EventID)) {
			return false, nil
		}
	}
	cp := *d
	r.s.deliver[d.ID.String()] = &cp
	return true, nil
}

func (r memWebhooks) ListDeliveries(_ context.Context, tenantID uuid.UUID, endpointID *uuid.UUID, limit int) ([]integrationDomain.WebhookDelivery, error) {
	out := []integrationDomain.WebhookDelivery{}
	for _, d := range r.s.deliver {
		if d.TenantID != tenantID {
			continue
		}
		if endpointID != nil && d.EndpointID != *endpointID {
			continue
		}
		out = append(out, *d)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r memWebhooks) GetDelivery(_ context.Context, tenantID, id uuid.UUID) (*integrationDomain.WebhookDelivery, error) {
	d, ok := r.s.deliver[id.String()]
	if !ok || d.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "webhook delivery not found")
	}
	cp := *d
	return &cp, nil
}

func (r memWebhooks) UpdateDelivery(_ context.Context, d *integrationDomain.WebhookDelivery) error {
	cur, ok := r.s.deliver[d.ID.String()]
	if !ok || cur.TenantID != d.TenantID {
		return apperror.New(apperror.CodeNotFound, "webhook delivery not found")
	}
	*cur = *d
	return nil
}

type memCSV struct{ s *memStore }

func (r memCSV) InsertJob(_ context.Context, j *integrationDomain.CSVJob) error {
	r.s.jobs[j.ID.String()] = j
	return nil
}

func (r memCSV) FindJobByIdempotency(_ context.Context, tenantID uuid.UUID, key string) (*integrationDomain.CSVJob, error) {
	for _, j := range r.s.jobs {
		if j.TenantID == tenantID && j.IdempotencyKey == key {
			cp := *j
			return &cp, nil
		}
	}
	return nil, nil
}

func (r memCSV) GetJob(_ context.Context, tenantID, id uuid.UUID) (*integrationDomain.CSVJob, error) {
	j, ok := r.s.jobs[id.String()]
	if !ok || j.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "csv job not found")
	}
	cp := *j
	return &cp, nil
}

func (r memCSV) UpdateJob(_ context.Context, j *integrationDomain.CSVJob) error {
	cur, ok := r.s.jobs[j.ID.String()]
	if !ok || cur.TenantID != j.TenantID {
		return apperror.New(apperror.CodeNotFound, "csv job not found")
	}
	*cur = *j
	return nil
}

func (r memCSV) ListJobs(_ context.Context, tenantID uuid.UUID, limit int) ([]integrationDomain.CSVJob, error) {
	out := []integrationDomain.CSVJob{}
	for _, j := range r.s.jobs {
		if j.TenantID == tenantID {
			out = append(out, *j)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r memCSV) ReplaceRows(_ context.Context, tenantID, jobID uuid.UUID, rows []integrationDomain.CSVJobRow) error {
	r.s.rows[jobID.String()] = append([]integrationDomain.CSVJobRow(nil), rows...)
	return nil
}

func (r memCSV) ListRows(_ context.Context, tenantID, jobID uuid.UUID) ([]integrationDomain.CSVJobRow, error) {
	return append([]integrationDomain.CSVJobRow(nil), r.s.rows[jobID.String()]...), nil
}

func (r memCSV) UpdateRow(_ context.Context, row *integrationDomain.CSVJobRow) error {
	rows := r.s.rows[row.JobID.String()]
	for i := range rows {
		if rows[i].RowNo == row.RowNo {
			rows[i] = *row
			r.s.rows[row.JobID.String()] = rows
			return nil
		}
	}
	return apperror.New(apperror.CodeNotFound, "csv row not found")
}

type memAuto struct{ s *memStore }

func (r memAuto) InsertRule(_ context.Context, rule *integrationDomain.AutomationRule) error {
	r.s.rules[rule.ID.String()] = rule
	return nil
}

func (r memAuto) FindRuleByIdempotency(_ context.Context, tenantID uuid.UUID, key string) (*integrationDomain.AutomationRule, error) {
	for _, rule := range r.s.rules {
		if rule.TenantID == tenantID && rule.IdempotencyKey == key {
			cp := *rule
			return &cp, nil
		}
	}
	return nil, nil
}

func (r memAuto) ListRules(_ context.Context, tenantID uuid.UUID) ([]integrationDomain.AutomationRule, error) {
	out := []integrationDomain.AutomationRule{}
	for _, rule := range r.s.rules {
		if rule.TenantID == tenantID {
			out = append(out, *rule)
		}
	}
	return out, nil
}

func (r memAuto) GetRule(_ context.Context, tenantID, id uuid.UUID) (*integrationDomain.AutomationRule, error) {
	rule, ok := r.s.rules[id.String()]
	if !ok || rule.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "automation rule not found")
	}
	cp := *rule
	return &cp, nil
}

func (r memAuto) UpdateRule(_ context.Context, rule *integrationDomain.AutomationRule) error {
	cur, ok := r.s.rules[rule.ID.String()]
	if !ok || cur.TenantID != rule.TenantID {
		return apperror.New(apperror.CodeNotFound, "automation rule not found")
	}
	*cur = *rule
	return nil
}

func (r memAuto) InsertRun(_ context.Context, run *integrationDomain.AutomationRun) (bool, error) {
	for _, existing := range r.s.runs {
		if existing.TenantID == run.TenantID && existing.RuleID == run.RuleID && existing.EventID == run.EventID {
			return false, nil
		}
	}
	cp := *run
	r.s.runs[run.ID.String()] = &cp
	return true, nil
}

func (r memAuto) FindRun(_ context.Context, tenantID, ruleID uuid.UUID, eventID string) (*integrationDomain.AutomationRun, error) {
	for _, run := range r.s.runs {
		if run.TenantID == tenantID && run.RuleID == ruleID && run.EventID == eventID {
			cp := *run
			return &cp, nil
		}
	}
	return nil, nil
}

func (r memAuto) ListRuns(_ context.Context, tenantID, ruleID uuid.UUID, limit int) ([]integrationDomain.AutomationRun, error) {
	out := []integrationDomain.AutomationRun{}
	for _, run := range r.s.runs {
		if run.TenantID == tenantID && run.RuleID == ruleID {
			out = append(out, *run)
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

type fakeImports struct{ s *memStore }

func (f fakeImports) ApplyRow(_ context.Context, _ uuid.UUID, _ string, _ map[string]string) error {
	f.s.applied++
	return nil
}

type fakeNotify struct{ s *memStore }

func (f fakeNotify) Notify(_ context.Context, _ uuid.UUID, _, _, _ string) error {
	f.s.notified++
	return nil
}

type fakeRecips struct{ n int }

func (f fakeRecips) RecipientCount(_ context.Context, _ uuid.UUID, _ string, _ map[string]string) (int, error) {
	return f.n, nil
}

type fakeWorkspaces struct{ role string }

func (f fakeWorkspaces) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (integrationApp.WorkspaceAccess, error) {
	if slug != testSlug {
		return integrationApp.WorkspaceAccess{}, apperror.New(apperror.CodeNotFound, "tenant not found")
	}
	return integrationApp.WorkspaceAccess{
		TenantID: testTenantID, TenantSlug: slug, TenantName: "Acme",
		Preset: "school", Lifecycle: "active", Role: f.role,
	}, nil
}

func newHandler(role string) (*Handler, *memStore) {
	store := newMemStore()
	svc := integrationApp.NewService(memFactory{store}, fakeTx{}, fixedClock{}, fakeGate{on: true},
		fakeImports{store}, fakeNotify{store}, fakeRecips{n: 7})
	return NewHandler(svc, fakeWorkspaces{role: role}), store
}

func call(t *testing.T, h *Handler, method, target string, role string, body any, params map[string]string) (int, map[string]any) {
	t.Helper()
	var buf *bytes.Buffer
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		buf = bytes.NewBuffer(raw)
	} else {
		buf = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, target, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{UserID: testUserID}))
	rctx := chi.NewRouteContext()
	if strings.Contains(target, "/tenants/") {
		rctx.URLParams.Add("tenantSlug", testSlug)
	}
	if params != nil {
		for k, v := range params {
			rctx.URLParams.Add(k, v)
		}
	}
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	switch {
	case strings.HasSuffix(target, "/credentials") && method == http.MethodPost:
		h.CreateCredential(rec, req)
	case strings.HasSuffix(target, "/credentials") && method == http.MethodGet:
		h.ListCredentials(rec, req)
	case strings.Contains(target, "/revoke"):
		h.RevokeCredential(rec, req)
	case strings.Contains(target, "/webhooks/deliveries") && strings.Contains(target, "/attempts"):
		h.RecordAttempt(rec, req)
	case strings.Contains(target, "/deliveries") && method == http.MethodPost:
		h.QueueDelivery(rec, req)
	case strings.Contains(target, "/deliveries") && method == http.MethodGet:
		h.ListDeliveries(rec, req)
	case strings.Contains(target, "/webhooks/") && method == http.MethodPut:
		h.UpdateEndpoint(rec, req)
	case strings.HasSuffix(target, "/webhooks") && method == http.MethodPost:
		h.CreateEndpoint(rec, req)
	case strings.HasSuffix(target, "/webhooks") && method == http.MethodGet:
		h.ListEndpoints(rec, req)
	case strings.Contains(target, "/csv-jobs") && strings.Contains(target, "/preview"):
		h.PreviewCSVJob(rec, req)
	case strings.Contains(target, "/csv-jobs") && strings.Contains(target, "/execute"):
		h.ExecuteCSVJob(rec, req)
	case strings.Contains(target, "/csv-jobs") && strings.Contains(target, "/rows"):
		h.ListCSVRows(rec, req)
	case strings.HasSuffix(target, "/csv-jobs") && method == http.MethodPost:
		h.CreateCSVJob(rec, req)
	case strings.HasSuffix(target, "/csv-jobs") && method == http.MethodGet:
		h.ListCSVJobs(rec, req)
	case strings.Contains(target, "/rules") && strings.Contains(target, "/preview"):
		h.PreviewRule(rec, req)
	case strings.Contains(target, "/rules") && strings.Contains(target, "/enable"):
		h.EnableRule(rec, req)
	case strings.Contains(target, "/rules") && strings.Contains(target, "/disable"):
		h.DisableRule(rec, req)
	case strings.Contains(target, "/runs") && method == http.MethodPost:
		h.RecordRun(rec, req)
	case strings.Contains(target, "/runs") && method == http.MethodGet:
		h.ListRuns(rec, req)
	case strings.Contains(target, "/rules/") && method == http.MethodPut:
		h.UpdateRule(rec, req)
	case strings.HasSuffix(target, "/rules") && method == http.MethodPost:
		h.CreateRule(rec, req)
	case strings.HasSuffix(target, "/rules") && method == http.MethodGet:
		h.ListRules(rec, req)
	default:
		t.Fatalf("unmapped route %s %s", method, target)
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	_ = role
	return rec.Code, out
}

func dataOf(t *testing.T, out map[string]any, key string) map[string]any {
	t.Helper()
	data, ok := out["data"].(map[string]any)
	if !ok {
		t.Fatalf("missing data envelope: %v", out)
	}
	v, ok := data[key].(map[string]any)
	if !ok {
		t.Fatalf("missing %s: %v", key, data)
	}
	return v
}

func TestCredentialRevokeFlow(t *testing.T) {
	h, _ := newHandler("admin")
	status, out := call(t, h, http.MethodPost, "/tenants/acme/integrations/credentials", "admin",
		map[string]any{"name": "sync", "scopes": []string{"import:learning"}, "idempotencyKey": "cred-1"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create credential status=%d body=%v", status, out)
	}
	cred := dataOf(t, out, "credential")
	secret, _ := out["data"].(map[string]any)["secret"].(string)
	if secret == "" {
		t.Fatal("secret should be returned once")
	}
	id, _ := cred["id"].(string)
	status, _ = call(t, h, http.MethodPost, "/tenants/acme/integrations/credentials", "admin",
		map[string]any{"name": "sync", "scopes": []string{"import:learning"}, "idempotencyKey": "cred-1"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("idempotent replay status=%d", status)
	}
	// Revoke via direct route simulation.
	status, out = call(t, h, http.MethodPost, "/tenants/acme/integrations/credentials/"+id+"/revoke", "admin",
		nil, map[string]string{"tenantSlug": testSlug, "credentialId": id})
	_ = out
	if status != http.StatusOK {
		t.Fatalf("revoke status=%d body=%v", status, out)
	}
}

func TestLearnerCannotManageIntegration(t *testing.T) {
	h, _ := newHandler("learner")
	status, _ := call(t, h, http.MethodPost, "/tenants/acme/integrations/credentials", "learner",
		map[string]any{"name": "x", "scopes": []string{"import:learning"}, "idempotencyKey": "k"}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("learner create should be denied, got %d", status)
	}
	status, _ = call(t, h, http.MethodGet, "/tenants/acme/integrations/credentials", "learner", nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("learner list should be denied, got %d", status)
	}
}

func TestWebhookCRUDRetryFlow(t *testing.T) {
	h, _ := newHandler("admin")
	status, out := call(t, h, http.MethodPost, "/tenants/acme/integrations/webhooks", "admin",
		map[string]any{"name": "hook", "url": "https://example.com/hook", "events": []string{"enrollment.created"}, "status": "active", "idempotencyKey": "hook-1"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create endpoint status=%d body=%v", status, out)
	}
	endpoint := dataOf(t, out, "endpoint")
	endpointID, _ := endpoint["id"].(string)
	status, out = call(t, h, http.MethodPut, "/tenants/acme/integrations/webhooks/"+endpointID, "admin",
		map[string]any{"name": "hook", "url": "https://example.com/hook2", "events": []string{"enrollment.created"}, "status": "active", "idempotencyKey": "hook-1"},
		map[string]string{"tenantSlug": testSlug, "endpointId": endpointID})
	if status != http.StatusOK {
		t.Fatalf("update endpoint status=%d body=%v", status, out)
	}
	status, out = call(t, h, http.MethodPost, "/tenants/acme/integrations/webhooks/"+endpointID+"/deliveries", "admin",
		map[string]any{"eventId": "evt-1", "eventType": "enrollment.created", "payload": map[string]any{"a": "b"}},
		map[string]string{"tenantSlug": testSlug, "endpointId": endpointID})
	if status != http.StatusCreated {
		t.Fatalf("queue delivery status=%d body=%v", status, out)
	}
	delivery := dataOf(t, out, "delivery")
	deliveryID, _ := delivery["id"].(string)
	status, out = call(t, h, http.MethodPost, "/tenants/acme/integrations/webhooks/deliveries/"+deliveryID+"/attempts", "admin",
		map[string]any{"success": false, "error": "timeout"},
		map[string]string{"tenantSlug": testSlug, "deliveryId": deliveryID})
	if status != http.StatusOK {
		t.Fatalf("record attempt status=%d body=%v", status, out)
	}
	d := dataOf(t, out, "delivery")
	if d["status"] != "pending" {
		t.Fatalf("failed attempt should stay pending, got %v", d)
	}
}

func TestCSVPreviewThenExecute(t *testing.T) {
	h, store := newHandler("admin")
	status, out := call(t, h, http.MethodPost, "/tenants/acme/integrations/csv-jobs", "admin",
		map[string]any{"kind": "import", "entity": "users", "mapping": map[string]string{"email": "email"}, "idempotencyKey": "job-1"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create job status=%d body=%v", status, out)
	}
	job := dataOf(t, out, "job")
	jobID, _ := job["id"].(string)
	status, out = call(t, h, http.MethodPost, "/tenants/acme/integrations/csv-jobs/"+jobID+"/preview", "admin",
		map[string]any{"rows": []map[string]string{{"email": "a@example.com"}, {"email": "bad"}}},
		map[string]string{"tenantSlug": testSlug, "jobId": jobID})
	_ = store
	if status != http.StatusOK {
		t.Fatalf("preview status=%d body=%v", status, out)
	}
	previewed := dataOf(t, out, "job")
	if previewed["state"] != "previewed" {
		t.Fatalf("job should be previewed, got %v", previewed)
	}
	status, out = call(t, h, http.MethodPost, "/tenants/acme/integrations/csv-jobs/"+jobID+"/execute", "admin",
		nil, map[string]string{"tenantSlug": testSlug, "jobId": jobID})
	if status != http.StatusOK {
		t.Fatalf("execute status=%d body=%v", status, out)
	}
	executed := dataOf(t, out, "job")
	if executed["state"] != "completed" {
		t.Fatalf("job should complete, got %v", executed)
	}
	status, _ = call(t, h, http.MethodGet, "/tenants/acme/integrations/csv-jobs", "admin", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("list jobs status=%d", status)
	}
}

func TestRulePreviewEnableRunIdempotent(t *testing.T) {
	h, store := newHandler("admin")
	status, out := call(t, h, http.MethodPost, "/tenants/acme/automations/rules", "admin",
		map[string]any{"template": "completion_notice", "name": "done", "triggerEvent": "course.completed",
			"filter": map[string]string{}, "action": "notify", "respectOptOut": true, "idempotencyKey": "rule-1"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create rule status=%d body=%v", status, out)
	}
	rule := dataOf(t, out, "rule")
	ruleID, _ := rule["id"].(string)
	if enabled, _ := rule["enabled"].(bool); enabled {
		t.Fatal("rule must start disabled")
	}
	status, _ = call(t, h, http.MethodPost, "/tenants/acme/automations/rules/"+ruleID+"/preview", "admin",
		nil, map[string]string{"tenantSlug": testSlug, "ruleId": ruleID})
	if status != http.StatusOK {
		t.Fatalf("preview status=%d", status)
	}
	status, _ = call(t, h, http.MethodPost, "/tenants/acme/automations/rules/"+ruleID+"/enable", "admin",
		nil, map[string]string{"tenantSlug": testSlug, "ruleId": ruleID})
	if status != http.StatusOK {
		t.Fatalf("enable status=%d", status)
	}
	status, out = call(t, h, http.MethodPost, "/tenants/acme/automations/rules/"+ruleID+"/runs", "admin",
		map[string]any{"eventId": "evt-9", "recipient": "u1", "optedOut": false},
		map[string]string{"tenantSlug": testSlug, "ruleId": ruleID})
	if status != http.StatusCreated {
		t.Fatalf("first run status=%d body=%v", status, out)
	}
	status, out = call(t, h, http.MethodPost, "/tenants/acme/automations/rules/"+ruleID+"/runs", "admin",
		map[string]any{"eventId": "evt-9", "recipient": "u1", "optedOut": false},
		map[string]string{"tenantSlug": testSlug, "ruleId": ruleID})
	if status != http.StatusOK {
		t.Fatalf("duplicate run should return 200, got %d", status)
	}
	if store.notified != 1 {
		t.Fatalf("duplicate event must not notify twice, notified=%d", store.notified)
	}
	status, out = call(t, h, http.MethodPost, "/tenants/acme/automations/rules/"+ruleID+"/runs", "admin",
		map[string]any{"eventId": "evt-10", "recipient": "u2", "optedOut": true},
		map[string]string{"tenantSlug": testSlug, "ruleId": ruleID})
	if status != http.StatusCreated {
		t.Fatalf("opt-out run status=%d", status)
	}
	run := dataOf(t, out, "run")
	if run["status"] != "skipped_opt_out" {
		t.Fatalf("opt-out should skip, got %v", run)
	}
}

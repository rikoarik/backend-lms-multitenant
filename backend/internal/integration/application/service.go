package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/integration/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service implements the WP15 integration and automation use cases. Business
// rules live in the domain package and here; handlers only decode input and
// map results. Cross-module effects go through ports; this module never writes
// another module's tables and never sends mail or push directly.
type Service struct {
	repos    RepoFactory
	tx       Transactor
	clock    Clock
	gate     ModuleGate
	imports  CSVImportSink
	notify   NotificationSink
	recips   RecipientResolver
}

// NewService wires the integration service. Nil ports fail dependent use cases
// closed with CodeUnavailable; they never degrade to demo behavior.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate,
	imports CSVImportSink, notify NotificationSink, recips RecipientResolver) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate,
		imports: imports, notify: notify, recips: recips}
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Now()
}

func tenantScope(actorID, tenantID uuid.UUID) db.Scope {
	return db.Scope{ActorID: actorID, TenantID: tenantID}
}

func validation(err error) error {
	if msg, ok := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

func (s *Service) ensureAccess(actor authn.Actor, access WorkspaceAccess) error {
	if !domain.CanReadIntegration(access.Role) {
		return apperror.New(apperror.CodeDenied, "integration requires owner, admin or branch administrator grant")
	}
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the workspace resolver is not configured")
	}
	return nil
}

func (s *Service) ensureManage(access WorkspaceAccess) error {
	if !domain.CanManageIntegration(access.Role) {
		return apperror.New(apperror.CodeDenied, "integration administration requires an owner or administrator grant")
	}
	return nil
}

func (s *Service) ensureEnabled(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if err := s.ensureAccess(actor, access); err != nil {
		return err
	}
	on, err := s.gate.Enabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "integration is not enabled for this workspace")
	}
	return nil
}

func newSecret() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", apperror.New(apperror.CodeInternal, "failed to generate credential")
	}
	return hex.EncodeToString(raw[:]), nil
}

func ptrUUID(id uuid.UUID) *uuid.UUID { return &id }

// ---------------------------------------------------------------------------
// Credentials
// ---------------------------------------------------------------------------

// CreateCredential mints a scoped credential. The plaintext secret is returned
// once and never persisted; only the hash is stored.
func (s *Service) CreateCredential(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CredentialInput) (CredentialResult, error) {
	if err := s.ensureManage(access); err != nil {
		return CredentialResult{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return CredentialResult{}, err
	}
	secret, err := newSecret()
	if err != nil {
		return CredentialResult{}, err
	}
	now := s.now()
	c := &domain.ServiceCredential{
		ID: uuid.New(), TenantID: access.TenantID,
		Name: in.Name, Scopes: append([]string(nil), in.Scopes...),
		SecretHash: domain.HashSecret(secret),
		IdempotencyKey: in.IdempotencyKey,
		CreatedBy: ptrUUID(actor.UserID), CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeCredential(c); err != nil {
		return CredentialResult{}, validation(err)
	}
	var existing *domain.ServiceCredential
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, ferr := s.repos.For(exec).Credentials().FindByIdempotency(ctx, access.TenantID, c.IdempotencyKey)
		if ferr != nil {
			return ferr
		}
		if found != nil {
			existing = found
			return nil
		}
		return s.repos.For(exec).Credentials().Insert(ctx, c)
	})
	if err != nil {
		return CredentialResult{}, err
	}
	if existing != nil {
		// Idempotent replay returns the stored record without the secret: the
		// plaintext was already shown exactly once at first creation.
		return CredentialResult{Credential: *existing}, nil
	}
	return CredentialResult{Credential: *c, Secret: secret}, nil
}

// ListCredentials lists scoped credentials without secret material.
func (s *Service) ListCredentials(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]domain.ServiceCredential, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.ServiceCredential
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, rerr := s.repos.For(exec).Credentials().List(ctx, access.TenantID)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.ServiceCredential{}
	}
	return out, nil
}

// RevokeCredential revokes a credential; verification afterwards fails closed.
func (s *Service) RevokeCredential(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) error {
	if err := s.ensureManage(access); err != nil {
		return err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return err
	}
	now := s.now()
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		cred, err := s.repos.For(exec).Credentials().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if cred.Revoked() {
			return nil
		}
		return s.repos.For(exec).Credentials().Revoke(ctx, access.TenantID, id, now)
	})
}

// VerifyCredentialScope checks a stored credential for one scope. Revoked or
// unknown credentials fail closed (SEC-09).
func (s *Service) VerifyCredentialScope(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, scope string) (bool, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return false, err
	}
	var ok bool
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		cred, cerr := s.repos.For(exec).Credentials().Get(ctx, access.TenantID, id)
		if cerr != nil {
			return cerr
		}
		ok = cred.HasScope(scope)
		return nil
	})
	if err != nil {
		return false, err
	}
	return ok, nil
}

// ---------------------------------------------------------------------------
// Webhooks
// ---------------------------------------------------------------------------

// CreateEndpoint registers a tenant webhook endpoint. The plaintext secret is
// returned once; only its hash persists.
func (s *Service) CreateEndpoint(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in EndpointInput) (domain.WebhookEndpoint, string, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.WebhookEndpoint{}, "", err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.WebhookEndpoint{}, "", err
	}
	secret, err := newSecret()
	if err != nil {
		return domain.WebhookEndpoint{}, "", err
	}
	now := s.now()
	e := &domain.WebhookEndpoint{
		ID: uuid.New(), TenantID: access.TenantID,
		Name: in.Name, URL: in.URL, Events: append([]string(nil), in.Events...),
		SecretHash: domain.HashSecret(secret),
		Status: in.Status, IdempotencyKey: in.IdempotencyKey,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeEndpoint(e); err != nil {
		return domain.WebhookEndpoint{}, "", validation(err)
	}
	var existing *domain.WebhookEndpoint
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, ferr := s.repos.For(exec).Webhooks().FindEndpointByIdempotency(ctx, access.TenantID, e.IdempotencyKey)
		if ferr != nil {
			return ferr
		}
		if found != nil {
			existing = found
			return nil
		}
		return s.repos.For(exec).Webhooks().InsertEndpoint(ctx, e)
	})
	if err != nil {
		return domain.WebhookEndpoint{}, "", err
	}
	if existing != nil {
		return *existing, "", nil
	}
	return *e, secret, nil
}

// ListEndpoints lists webhook endpoints without secret material.
func (s *Service) ListEndpoints(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]domain.WebhookEndpoint, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.WebhookEndpoint
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, rerr := s.repos.For(exec).Webhooks().ListEndpoints(ctx, access.TenantID)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.WebhookEndpoint{}
	}
	return out, nil
}

// UpdateEndpoint changes URL, event filter or status.
func (s *Service) UpdateEndpoint(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in EndpointInput) (domain.WebhookEndpoint, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.WebhookEndpoint{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.WebhookEndpoint{}, err
	}
	now := s.now()
	var out domain.WebhookEndpoint
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		current, cerr := s.repos.For(exec).Webhooks().GetEndpoint(ctx, access.TenantID, id)
		if cerr != nil {
			return cerr
		}
		current.Name = in.Name
		current.URL = in.URL
		current.Events = append([]string(nil), in.Events...)
		if in.Status != "" {
			current.Status = in.Status
		}
		current.UpdatedAt = now
		if verr := domain.NormalizeEndpoint(current); verr != nil {
			return validation(verr)
		}
		if uerr := s.repos.For(exec).Webhooks().UpdateEndpoint(ctx, current); uerr != nil {
			return uerr
		}
		out = *current
		return nil
	})
	if err != nil {
		return domain.WebhookEndpoint{}, err
	}
	return out, nil
}

// QueueDelivery records one outbound delivery (append-only, idempotent per
// endpoint+event and per idempotency key). Payload PII is never stored; only
// the payload hash is.
func (s *Service) QueueDelivery(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in DeliveryInput) (domain.WebhookDelivery, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.WebhookDelivery{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.WebhookDelivery{}, err
	}
	eventType := in.EventType
	eventID := in.EventID
	if eventID == "" {
		return domain.WebhookDelivery{}, apperror.New(apperror.CodeValidation, "event id is required")
	}
	now := s.now()
	delivery := domain.WebhookDelivery{
		ID: uuid.New(), TenantID: access.TenantID, EndpointID: in.EndpointID,
		EventID: eventID, EventType: eventType,
		PayloadHash: domain.PayloadHash(in.Payload),
		Status: domain.DeliveryPending,
		IdempotencyKey: access.TenantID.String() + ":" + in.EndpointID.String() + ":" + eventID,
		CreatedAt: now, UpdatedAt: now,
	}
	var out domain.WebhookDelivery
	var duplicate bool
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		endpoint, cerr := s.repos.For(exec).Webhooks().GetEndpoint(ctx, access.TenantID, in.EndpointID)
		if cerr != nil {
			return cerr
		}
		if !endpoint.Enabled() {
			return apperror.New(apperror.CodeValidation, "webhook endpoint is disabled")
		}
		if eventType != "" && !endpoint.WantsEvent(eventType) {
			return apperror.New(apperror.CodeValidation, "endpoint is not subscribed to this event")
		}
		inserted, ierr := s.repos.For(exec).Webhooks().InsertDelivery(ctx, &delivery)
		if ierr != nil {
			return ierr
		}
		if !inserted {
			duplicate = true
			existing, gerr := s.repos.For(exec).Webhooks().GetDelivery(ctx, access.TenantID, delivery.ID)
			if gerr == nil && existing != nil {
				out = *existing
				return nil
			}
			// Fall back to the queued intent; the unique guard already kept one row.
			out = delivery
			return nil
		}
		out = delivery
		return nil
	})
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	_ = duplicate
	return out, nil
}

// ListDeliveries lists deliveries, optionally filtered by endpoint.
func (s *Service) ListDeliveries(ctx context.Context, actor authn.Actor, access WorkspaceAccess, endpointID *uuid.UUID) ([]domain.WebhookDelivery, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.WebhookDelivery
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, rerr := s.repos.For(exec).Webhooks().ListDeliveries(ctx, access.TenantID, endpointID, 100)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.WebhookDelivery{}
	}
	return out, nil
}

// RecordDeliveryAttempt advances retry state: delivered stays delivered,
// failure moves to pending with backoff until the max attempt, then failed.
// A real transport worker applies the outcome; this module only records it.
func (s *Service) RecordDeliveryAttempt(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in AttemptInput) (domain.WebhookDelivery, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.WebhookDelivery{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.WebhookDelivery{}, err
	}
	now := s.now()
	var out domain.WebhookDelivery
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		current, cerr := s.repos.For(exec).Webhooks().GetDelivery(ctx, access.TenantID, id)
		if cerr != nil {
			return cerr
		}
		next := *current
		if in.Success {
			if verr := domain.ValidateDeliveryTransition(next.Status, domain.DeliveryDelivered); verr != nil {
				return validation(verr)
			}
			next.Status = domain.DeliveryDelivered
			next.Attempt++
			next.NextRetryAt = nil
			next.LastError = ""
		} else {
			status, retryAt := domain.NextRetry(now, next.Attempt)
			if verr := domain.ValidateDeliveryTransition(next.Status, status); verr != nil {
				return validation(verr)
			}
			next.Status = status
			next.Attempt++
			next.NextRetryAt = retryAt
			next.LastError = in.Error
			if len(next.LastError) > 500 {
				next.LastError = next.LastError[:500]
			}
		}
		next.UpdatedAt = now
		if uerr := s.repos.For(exec).Webhooks().UpdateDelivery(ctx, &next); uerr != nil {
			return uerr
		}
		out = next
		return nil
	})
	if err != nil {
		return domain.WebhookDelivery{}, err
	}
	return out, nil
}

// VerifyEndpointSignature recomputes the HMAC over the payload with the stored
// secret hash. No scope escalation is possible from an event payload.
func (s *Service) VerifyEndpointSignature(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, payload []byte, signature string) (bool, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return false, err
	}
	var ok bool
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		endpoint, cerr := s.repos.For(exec).Webhooks().GetEndpoint(ctx, access.TenantID, id)
		if cerr != nil {
			return cerr
		}
		ok = domain.VerifySignature(endpoint.SecretHash, payload, signature)
		return nil
	})
	if err != nil {
		return false, err
	}
	return ok, nil
}

// ---------------------------------------------------------------------------
// CSV jobs (preview without write, then execute)
// ---------------------------------------------------------------------------

// CreateCSVJob creates a job draft with mapping. No row is applied here.
func (s *Service) CreateCSVJob(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CSVJobInput) (domain.CSVJob, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.CSVJob{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.CSVJob{}, err
	}
	now := s.now()
	mapping := map[string]string{}
	for k, v := range in.Mapping {
		mapping[k] = v
	}
	j := &domain.CSVJob{
		ID: uuid.New(), TenantID: access.TenantID,
		Kind: in.Kind, Entity: in.Entity, Mapping: mapping,
		State: domain.JobDraft, IdempotencyKey: in.IdempotencyKey,
		CreatedBy: ptrUUID(actor.UserID), CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeJob(j); err != nil {
		return domain.CSVJob{}, validation(err)
	}
	var existing *domain.CSVJob
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, ferr := s.repos.For(exec).CSV().FindJobByIdempotency(ctx, access.TenantID, j.IdempotencyKey)
		if ferr != nil {
			return ferr
		}
		if found != nil {
			existing = found
			return nil
		}
		return s.repos.For(exec).CSV().InsertJob(ctx, j)
	})
	if err != nil {
		return domain.CSVJob{}, err
	}
	if existing != nil {
		return *existing, nil
	}
	return *j, nil
}

// PreviewCSVJob validates rows without writing. Partial errors stay visible
// per row; nothing is applied.
func (s *Service) PreviewCSVJob(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, rows []map[string]string) (domain.CSVJob, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.CSVJob{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.CSVJob{}, err
	}
	if len(rows) == 0 {
		return domain.CSVJob{}, apperror.New(apperror.CodeValidation, "at least one row is required")
	}
	if len(rows) > 1000 {
		return domain.CSVJob{}, apperror.New(apperror.CodeValidation, "at most 1000 rows per preview")
	}
	now := s.now()
	var out domain.CSVJob
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		job, gerr := s.repos.For(exec).CSV().GetJob(ctx, access.TenantID, id)
		if gerr != nil {
			return gerr
		}
		if job.State != domain.JobDraft && job.State != domain.JobPreviewed && job.State != domain.JobFailed {
			return apperror.New(apperror.CodeValidation, "job cannot be previewed in its current state")
		}
		statuses, errs := domain.PreviewCSV(job.Entity, rows)
		stored := make([]domain.CSVJobRow, 0, len(rows))
		valid, invalid := 0, 0
		for i, row := range rows {
			data := map[string]string{}
			for k, v := range row {
				data[k] = v
			}
			r := domain.CSVJobRow{
				TenantID: access.TenantID, JobID: job.ID, RowNo: i + 1,
				Status: statuses[i], Error: errs[i], Data: data,
			}
			if r.Status == domain.RowValid {
				valid++
			} else {
				invalid++
			}
			stored = append(stored, r)
		}
		if rerr := s.repos.For(exec).CSV().ReplaceRows(ctx, access.TenantID, job.ID, stored); rerr != nil {
			return rerr
		}
		job.State = domain.JobPreviewed
		job.TotalRows = len(rows)
		job.ValidRows = valid
		job.InvalidRows = invalid
		job.AppliedRows = 0
		job.Error = ""
		job.UpdatedAt = now
		if uerr := s.repos.For(exec).CSV().UpdateJob(ctx, job); uerr != nil {
			return uerr
		}
		out = *job
		return nil
	})
	if err != nil {
		return domain.CSVJob{}, err
	}
	return out, nil
}

// ListCSVJobs lists jobs newest first.
func (s *Service) ListCSVJobs(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]domain.CSVJob, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.CSVJob
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, rerr := s.repos.For(exec).CSV().ListJobs(ctx, access.TenantID, 100)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.CSVJob{}
	}
	return out, nil
}

// ListCSVRows returns per-row preview/apply results.
func (s *Service) ListCSVRows(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) ([]domain.CSVJobRow, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.CSVJobRow
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		if _, gerr := s.repos.For(exec).CSV().GetJob(ctx, access.TenantID, id); gerr != nil {
			return gerr
		}
		rows, rerr := s.repos.For(exec).CSV().ListRows(ctx, access.TenantID, id)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.CSVJobRow{}
	}
	return out, nil
}

// ExecuteCSVJob applies previewed valid rows through the owning module's
// import sink (users follow the existing invite flow; no duplicate tenant is
// created here). Row errors are recorded per row and stay visible.
func (s *Service) ExecuteCSVJob(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (domain.CSVJob, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.CSVJob{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.CSVJob{}, err
	}
	if s.imports == nil {
		return domain.CSVJob{}, apperror.New(apperror.CodeUnavailable, "the csv import sink is not configured")
	}
	now := s.now()
	var out domain.CSVJob
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		job, gerr := s.repos.For(exec).CSV().GetJob(ctx, access.TenantID, id)
		if gerr != nil {
			return gerr
		}
		if job.State != domain.JobPreviewed {
			return apperror.New(apperror.CodeValidation, "job must be previewed before execution")
		}
		rows, rerr := s.repos.For(exec).CSV().ListRows(ctx, access.TenantID, job.ID)
		if rerr != nil {
			return rerr
		}
		job.State = domain.JobExecuting
		job.UpdatedAt = now
		if uerr := s.repos.For(exec).CSV().UpdateJob(ctx, job); uerr != nil {
			return uerr
		}
		applied, failed := 0, 0
		for i := range rows {
			row := &rows[i]
			if row.Status != domain.RowValid {
				continue
			}
			if aerr := s.imports.ApplyRow(ctx, access.TenantID, job.Entity, row.Data); aerr != nil {
				row.Status = domain.RowFailed
				if msg, ok := apperror.As(aerr); ok {
					row.Error = string(msg.Code) + ": " + msg.Message
				} else {
					row.Error = "apply failed"
				}
				if len(row.Error) > 500 {
					row.Error = row.Error[:500]
				}
				if uerr := s.repos.For(exec).CSV().UpdateRow(ctx, row); uerr != nil {
					return uerr
				}
				failed++
				continue
			}
			row.Status = domain.RowApplied
			row.Error = ""
			if uerr := s.repos.For(exec).CSV().UpdateRow(ctx, row); uerr != nil {
				return uerr
			}
			applied++
		}
		job.AppliedRows = applied
		job.UpdatedAt = s.now()
		if failed > 0 && applied == 0 {
			job.State = domain.JobFailed
			job.Error = "no rows applied"
		} else {
			job.State = domain.JobCompleted
			job.Error = ""
		}
		if uerr := s.repos.For(exec).CSV().UpdateJob(ctx, job); uerr != nil {
			return uerr
		}
		out = *job
		return nil
	})
	if err != nil {
		return domain.CSVJob{}, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Automation
// ---------------------------------------------------------------------------

// CreateRule creates a disabled-by-default template rule.
func (s *Service) CreateRule(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in RuleInput) (domain.AutomationRule, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.AutomationRule{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.AutomationRule{}, err
	}
	now := s.now()
	filter := map[string]string{}
	for k, v := range in.Filter {
		filter[k] = v
	}
	r := &domain.AutomationRule{
		ID: uuid.New(), TenantID: access.TenantID,
		Template: in.Template, Name: in.Name, TriggerEvent: in.TriggerEvent,
		Filter: filter, Action: in.Action, Enabled: false,
		RespectOptOut: in.RespectOptOut,
		IdempotencyKey: in.IdempotencyKey,
		CreatedAt: now, UpdatedAt: now,
	}
	// Rules start disabled even when the caller asks for enabled; enable is an
	// explicit second step after preview.
	if err := domain.NormalizeRule(r); err != nil {
		return domain.AutomationRule{}, validation(err)
	}
	var existing *domain.AutomationRule
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, ferr := s.repos.For(exec).Automations().FindRuleByIdempotency(ctx, access.TenantID, r.IdempotencyKey)
		if ferr != nil {
			return ferr
		}
		if found != nil {
			existing = found
			return nil
		}
		return s.repos.For(exec).Automations().InsertRule(ctx, r)
	})
	if err != nil {
		return domain.AutomationRule{}, err
	}
	if existing != nil {
		return *existing, nil
	}
	return *r, nil
}

// ListRules lists automation rules.
func (s *Service) ListRules(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]domain.AutomationRule, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.AutomationRule
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, rerr := s.repos.For(exec).Automations().ListRules(ctx, access.TenantID)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.AutomationRule{}
	}
	return out, nil
}

// UpdateRule changes template, trigger, filter or action. Enabled flips only
// through SetRuleEnabled after preview.
func (s *Service) UpdateRule(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in RuleInput) (domain.AutomationRule, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.AutomationRule{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.AutomationRule{}, err
	}
	now := s.now()
	var out domain.AutomationRule
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		current, cerr := s.repos.For(exec).Automations().GetRule(ctx, access.TenantID, id)
		if cerr != nil {
			return cerr
		}
		filter := map[string]string{}
		for k, v := range in.Filter {
			filter[k] = v
		}
		current.Template = in.Template
		current.Name = in.Name
		current.TriggerEvent = in.TriggerEvent
		current.Filter = filter
		current.Action = in.Action
		current.RespectOptOut = in.RespectOptOut
		current.UpdatedAt = now
		if verr := domain.NormalizeRule(current); verr != nil {
			return validation(verr)
		}
		if uerr := s.repos.For(exec).Automations().UpdateRule(ctx, current); uerr != nil {
			return uerr
		}
		out = *current
		return nil
	})
	if err != nil {
		return domain.AutomationRule{}, err
	}
	return out, nil
}

// PreviewRule estimates recipients before enable. It never enables the rule.
func (s *Service) PreviewRule(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (RulePreview, error) {
	if err := s.ensureManage(access); err != nil {
		return RulePreview{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return RulePreview{}, err
	}
	var rule *domain.AutomationRule
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, ferr := s.repos.For(exec).Automations().GetRule(ctx, access.TenantID, id)
		if ferr != nil {
			return ferr
		}
		rule = found
		return nil
	})
	if err != nil {
		return RulePreview{}, err
	}
	preview := RulePreview{Template: rule.Template, TriggerEvent: rule.TriggerEvent}
	if s.recips == nil {
		preview.Resolved = false
		preview.Note = "recipient resolver is not configured"
		return preview, nil
	}
	count, rerr := s.recips.RecipientCount(ctx, access.TenantID, rule.Template, rule.Filter)
	if rerr != nil {
		preview.Resolved = false
		preview.Note = "recipient estimate unavailable"
		return preview, nil
	}
	preview.EstimatedCount = count
	preview.Resolved = true
	return preview, nil
}

// SetRuleEnabled enables or disables a rule explicitly after preview.
func (s *Service) SetRuleEnabled(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, enabled bool) (domain.AutomationRule, error) {
	if err := s.ensureManage(access); err != nil {
		return domain.AutomationRule{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return domain.AutomationRule{}, err
	}
	now := s.now()
	var out domain.AutomationRule
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		current, cerr := s.repos.For(exec).Automations().GetRule(ctx, access.TenantID, id)
		if cerr != nil {
			return cerr
		}
		current.Enabled = enabled
		current.UpdatedAt = now
		if verr := domain.NormalizeRule(current); verr != nil {
			return validation(verr)
		}
		if uerr := s.repos.For(exec).Automations().UpdateRule(ctx, current); uerr != nil {
			return uerr
		}
		out = *current
		return nil
	})
	if err != nil {
		return domain.AutomationRule{}, err
	}
	return out, nil
}

// RecordRun records one automation execution for an event. The unique guard on
// (tenant_id, rule_id, event_id) makes duplicates a no-op that returns the
// existing run. Disabled rules and opt-outs are recorded as skips; no message
// is sent for them. Optional notifications go through the notification sink;
// transactional guarantees are unchanged when the sink is absent.
func (s *Service) RecordRun(ctx context.Context, actor authn.Actor, access WorkspaceAccess, ruleID uuid.UUID, in RunInput) (RunResult, error) {
	if err := s.ensureManage(access); err != nil {
		return RunResult{}, err
	}
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return RunResult{}, err
	}
	if in.EventID == "" {
		return RunResult{}, apperror.New(apperror.CodeValidation, "event id is required")
	}
	var out RunResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rule, cerr := s.repos.For(exec).Automations().GetRule(ctx, access.TenantID, ruleID)
		if cerr != nil {
			return cerr
		}
		status := domain.ResolveRun(*rule, in.OptedOut)
		detail := rule.Action
		if status != domain.RunDelivered {
			detail = status
		}
		run := &domain.AutomationRun{
			ID: uuid.New(), TenantID: access.TenantID, RuleID: rule.ID,
			EventID: in.EventID, Status: status, Detail: detail,
			CreatedAt: s.now(),
		}
		inserted, ierr := s.repos.For(exec).Automations().InsertRun(ctx, run)
		if ierr != nil {
			return ierr
		}
		if !inserted {
			existing, gerr := s.repos.For(exec).Automations().FindRun(ctx, access.TenantID, rule.ID, in.EventID)
			if gerr != nil {
				return gerr
			}
			if existing == nil {
				return apperror.New(apperror.CodeConflict, "automation event was already recorded")
			}
			out = RunResult{Run: *existing, Duplicate: true}
			return nil
		}
		if status == domain.RunDelivered && s.notify != nil && in.Recipient != "" {
			if nerr := s.notify.Notify(ctx, access.TenantID, rule.Template, in.EventID, in.Recipient); nerr != nil {
				return nerr
			}
		}
		out = RunResult{Run: *run}
		return nil
	})
	if err != nil {
		return RunResult{}, err
	}
	return out, nil
}

// ListRuns lists executions for a rule, newest first.
func (s *Service) ListRuns(ctx context.Context, actor authn.Actor, access WorkspaceAccess, ruleID uuid.UUID) ([]domain.AutomationRun, error) {
	if err := s.ensureEnabled(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.AutomationRun
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		if _, gerr := s.repos.For(exec).Automations().GetRule(ctx, access.TenantID, ruleID); gerr != nil {
			return gerr
		}
		rows, rerr := s.repos.For(exec).Automations().ListRuns(ctx, access.TenantID, ruleID, 100)
		if rerr != nil {
			return rerr
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.AutomationRun{}
	}
	return out, nil
}

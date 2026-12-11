package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// ReportPeriod is the provisional measurement window. A real term boundary
// comes from tenant configuration at G1 (ADR-008).
const reportPeriodDays = 30

// ReportCatalog computes the two measured reports from scoped projections. The
// two unimplemented definitions stay explicitly "not measured".
func (s *Service) ReportCatalog(ctx context.Context, actor authn.Actor, access WorkspaceAccess, branchID *uuid.UUID) (ReportCatalogView, error) {
	if !domain.CanReadReports(access.Role) {
		return ReportCatalogView{}, apperror.New(apperror.CodeDenied, "reports require an administrator or finance grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return ReportCatalogView{}, err
	}
	now := s.now()
	from := now.AddDate(0, 0, -reportPeriodDays)
	var out ReportCatalogView
	out.From, out.To = from, now
	out.PeriodLabel = "Last 30 days"
	out.BranchScoped = branchID != nil
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		completion, completionSample, err := repos.Reports().Completion(ctx, access.TenantID, branchID)
		if err != nil {
			return err
		}
		score, scoreSample, err := repos.Reports().ScoreMean(ctx, access.TenantID, branchID)
		if err != nil {
			return err
		}
		for _, def := range domain.ReportCatalog {
			measurement := ReportMeasurement{Definition: def}
			switch def.ID {
			case "rep_completion":
				if completionSample > 0 {
					value := completion
					measurement.Value = &value
					measurement.Note = "Measured from active enrolments in this scope."
				} else {
					measurement.Note = "Not measured: no active enrolment in this scope."
				}
			case "rep_scores":
				if scoreSample > 0 {
					value := score
					measurement.Value = &value
					measurement.Note = "Measured from released results in this scope."
				} else {
					measurement.Note = "Not measured: no released grade in this scope."
				}
			case "rep_attendance":
				measurement.Note = "Not measured: live sessions are not implemented in this build."
			case "rep_engagement":
				measurement.Note = "Not measured: no learning event store exists in this build."
			}
			out.Definitions = append(out.Definitions, measurement)
		}
		return nil
	})
	if err != nil {
		return ReportCatalogView{}, err
	}
	return out, nil
}

// ExportJobs lists scoped jobs. No file exists until a worker is connected.
func (s *Service) ExportJobs(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (ExportJobsView, error) {
	if !domain.CanReadReports(access.Role) {
		return ExportJobsView{}, apperror.New(apperror.CodeDenied, "reports require an administrator or finance grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return ExportJobsView{}, err
	}
	var out ExportJobsView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		jobs, err := s.repos.For(exec).Reports().Exports(ctx, access.TenantID)
		if err != nil {
			return err
		}
		out.Jobs = jobs
		out.Definitions = domain.ReportCatalog
		return nil
	})
	if err != nil {
		return ExportJobsView{}, err
	}
	return out, nil
}

// RequestExport queues a job. A repeated active request returns the original
// job rather than creating a duplicate.
func (s *Service) RequestExport(ctx context.Context, actor authn.Actor, access WorkspaceAccess, definitionID, format string) (ExportRequestResult, error) {
	if !domain.CanRequestExport(access.Role) {
		return ExportRequestResult{}, apperror.New(apperror.CodeDenied, "requesting an export requires an administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return ExportRequestResult{}, err
	}
	definitionID = strings.TrimSpace(definitionID)
	format = strings.TrimSpace(format)
	def, ok := domain.ReportDefinitionByID(definitionID)
	if !ok {
		return ExportRequestResult{}, apperror.New(apperror.CodeValidation, "unknown report definition")
	}
	if !domain.ValidExportFormat(format) {
		return ExportRequestResult{}, apperror.New(apperror.CodeValidation, "format must be csv or xlsx")
	}
	now := s.now()
	var out ExportRequestResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repo := s.repos.For(exec).Reports()
		if err := repo.LockExportRequest(ctx, access.TenantID, definitionID, format); err != nil {
			return err
		}
		existing, err := repo.FindActiveExport(ctx, access.TenantID, definitionID, format)
		if err != nil {
			return err
		}
		if existing != nil {
			out = ExportRequestResult{
				JobID: existing.ID, DefinitionID: existing.DefinitionID, Format: existing.Format,
				Created: false, Status: "recorded",
				Message: "This export is already queued; no duplicate was created and the original timestamp is unchanged.",
			}
			return nil
		}
		job := &domain.ReportExport{
			ID: uuid.New(), TenantID: access.TenantID,
			DefinitionID: def.ID, DefinitionLabel: def.Label,
			Format: format, State: "queued", RequestedAt: now,
			RequestedByID: &actor.UserID,
		}
		if err := repo.InsertExport(ctx, job); err != nil {
			return err
		}
		out = ExportRequestResult{
			JobID: job.ID, DefinitionID: job.DefinitionID, Format: job.Format,
			Created: true, Status: "queued",
			Message: "Export queued. No worker is connected in this build, so no file was produced.",
		}
		return nil
	})
	if err != nil {
		return ExportRequestResult{}, err
	}
	return out, nil
}

// Exported for transport tests: whether the queue result created a new row.
func (r ExportRequestResult) IsNew() bool { return r.Created }

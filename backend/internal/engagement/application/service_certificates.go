package application

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

const revokeReasonMinimum = 8

// Certificates returns the staff register. Eligibility is server-computed from
// the completion projection; a missing active template blocks issuance.
func (s *Service) Certificates(ctx context.Context, actor authn.Actor, access WorkspaceAccess, branchID *uuid.UUID) (CertificatesView, error) {
	if !domain.CanReadCertificates(access.Role) {
		return CertificatesView{}, apperror.New(apperror.CodeDenied, "the certificate register requires a staff grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CertificatesView{}, err
	}
	var out CertificatesView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		templates, err := repos.Certificates().Templates(ctx, access.TenantID)
		if err != nil {
			return err
		}
		template, err := repos.Certificates().ActiveTemplate(ctx, access.TenantID)
		if err != nil {
			return err
		}
		candidates, err := repos.Certificates().Candidates(ctx, access.TenantID, branchID)
		if err != nil {
			return err
		}
		certificates, err := repos.Certificates().Certificates(ctx, access.TenantID)
		if err != nil {
			return err
		}
		byCandidate := make(map[string]domain.Certificate, len(certificates))
		for _, cert := range certificates {
			byCandidate[cert.OfferingID.String()+":"+cert.LearnerUserID.String()] = cert
		}
		rows := make([]CertificateRow, 0, len(candidates))
		for _, candidate := range candidates {
			row := CertificateRow{
				ID:                candidate.EnrollmentID.String(),
				LearnerName:       candidate.LearnerName,
				OfferingTitle:     candidate.CourseTitle,
				BranchName:        candidate.BranchName,
				CompletedAt:       candidate.CompletedAt,
				CompletionPercent: candidate.CompletionPercent,
			}
			if template != nil {
				row.TemplateID = template.ID.String()
			}
			if cert, ok := byCandidate[candidate.OfferingID.String()+":"+candidate.LearnerUserID.String()]; ok {
				row.ID = cert.ID.String()
				row.TemplateID = cert.TemplateID.String()
				row.Eligibility = cert.State
				idText := cert.ID.String()
				row.CertificateID = &idText
				row.IssuedAt = ptrTime(cert.IssuedAt)
				row.RevokedReason = cert.RevokedReason
			} else if template != nil && candidate.Eligible() {
				row.Eligibility = "eligible"
			} else {
				row.Eligibility = "pending"
			}
			rows = append(rows, row)
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].LearnerName == rows[j].LearnerName {
				return rows[i].OfferingTitle < rows[j].OfferingTitle
			}
			return rows[i].LearnerName < rows[j].LearnerName
		})
		counts := map[string]int{"eligible": 0, "pending": 0, "issued": 0, "revoked": 0}
		for _, row := range rows {
			counts[row.Eligibility]++
		}
		out.Templates = templates
		out.Rows = rows
		out.Counts = counts
		out.TemplateReady = template != nil
		out.RevokeNeedsText = "Revoking a certificate needs a reason of at least 8 characters and keeps the issued record."
		if template == nil {
			out.IssueBlocked = "No active certificate template is configured, so issuance is unavailable."
		}
		return nil
	})
	if err != nil {
		return CertificatesView{}, err
	}
	return out, nil
}

// SaveTemplate creates the tenant's certificate authority record. Only the
// oldest active template is used for issuance; creating a template never
// retroactively issues anything.
func (s *Service) SaveTemplate(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CertificateTemplateInput) (*domain.CertificateTemplate, error) {
	if !domain.CanManageCertificates(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "certificate templates require an administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	t := &domain.CertificateTemplate{
		ID: uuid.New(), Name: in.Name, Issuer: in.Issuer,
		Criteria: in.Criteria, ValidityMonths: in.ValidityMonths,
		Status: "active", CreatedAt: now,
	}
	if err := domain.NormalizeTemplate(t); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Certificates().InsertTemplate(ctx, access.TenantID, t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// ChangeCertificate issues or revokes one credential. Issuance is idempotent by
// the unique candidate constraint; revocation keeps the row and its reason.
func (s *Service) ChangeCertificate(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CertificateChangeInput) (CertificateChangeResult, error) {
	if !domain.CanManageCertificates(access.Role) {
		return CertificateChangeResult{}, apperror.New(apperror.CodeDenied, "certificate issuance requires an administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CertificateChangeResult{}, err
	}
	now := s.now()
	var out CertificateChangeResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		switch strings.TrimSpace(in.Intent) {
		case "issue":
			template, err := repos.Certificates().ActiveTemplate(ctx, access.TenantID)
			if err != nil {
				return err
			}
			if template == nil {
				return apperror.New(apperror.CodeUnavailable, "no active certificate template is configured")
			}
			candidate, err := repos.Certificates().CandidateByEnrollment(ctx, access.TenantID, in.RowID)
			if err != nil {
				return err
			}
			if candidate == nil {
				return apperror.New(apperror.CodeNotFound, "certificate record not found")
			}
			if !candidate.Eligible() {
				return apperror.New(apperror.CodeConflict, "the completion rule is not met for this learner")
			}
			existing, err := repos.Certificates().CertificateForCandidate(ctx, access.TenantID, candidate.OfferingID, candidate.LearnerUserID)
			if err != nil {
				return err
			}
			if existing != nil {
				return apperror.New(apperror.CodeConflict, "this learner already holds a certificate for the offering")
			}
			token, err := newVerificationToken()
			if err != nil {
				return err
			}
			cert := &domain.Certificate{
				ID: uuid.New(), TenantID: access.TenantID, TemplateID: template.ID,
				LearnerUserID: candidate.LearnerUserID, OfferingID: candidate.OfferingID,
				CourseID: candidate.CourseID, CourseTitle: candidate.CourseTitle,
				LearnerName: candidate.LearnerName, Issuer: template.Issuer,
				State: "issued", VerificationToken: token,
				CompletionPercent: candidate.CompletionPercent,
				IssuedAt:          now,
			}
			if template.ValidityMonths > 0 {
				expires := now.AddDate(0, template.ValidityMonths, 0)
				cert.ExpiresAt = &expires
			}
			if err := repos.Certificates().Insert(ctx, cert); err != nil {
				return err
			}
			out = CertificateChangeResult{CertificateID: cert.ID, Status: "issued", Message: "Certificate issued. The opaque verification token is stored; no PDF provider is connected."}
			return nil
		case "revoke":
			cert, err := repos.Certificates().Get(ctx, access.TenantID, in.RowID)
			if err != nil {
				return err
			}
			if cert == nil {
				return apperror.New(apperror.CodeNotFound, "certificate not found")
			}
			if cert.State != "issued" {
				return apperror.New(apperror.CodeConflict, "only an issued certificate can be revoked")
			}
			reason := strings.TrimSpace(in.Reason)
			if len([]rune(reason)) < revokeReasonMinimum {
				return apperror.New(apperror.CodeValidation, "a revocation reason of at least 8 characters is required")
			}
			if err := repos.Certificates().Revoke(ctx, access.TenantID, in.RowID, now, reason); err != nil {
				return err
			}
			out = CertificateChangeResult{CertificateID: cert.ID, Status: "revoked", Message: "Certificate revoked. The record and its reason are kept."}
			return nil
		default:
			return apperror.New(apperror.CodeValidation, "intent must be issue or revoke")
		}
	})
	if err != nil {
		return CertificateChangeResult{}, err
	}
	return out, nil
}

// LearnerCertificates returns the caller's own issued/revoked credentials and
// the active courses that have no credential yet.
func (s *Service) LearnerCertificates(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (LearnerCertificatesView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerCertificatesView{}, err
	}
	var out LearnerCertificatesView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		certificates, err := repos.Certificates().ForLearner(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		candidates, err := repos.Certificates().CandidatesForLearner(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		withCertificate := make(map[string]bool, len(certificates))
		for _, cert := range certificates {
			withCertificate[cert.OfferingID.String()] = true
			out.Certificates = append(out.Certificates, LearnerCertificate{
				ID: cert.ID.String(), CourseTitle: cert.CourseTitle, State: cert.State,
				IssuedAt: ptrTime(cert.IssuedAt), VerificationToken: cert.VerificationToken,
				RevokedReason: cert.RevokedReason,
			})
		}
		for _, candidate := range candidates {
			if withCertificate[candidate.OfferingID.String()] {
				continue
			}
			out.Pending = append(out.Pending, LearnerPending{
				OfferingID: candidate.OfferingID.String(), CourseTitle: candidate.CourseTitle,
			})
		}
		out.Policy = "Certificates are issued only after the completion rule is met. Revocation keeps a reason and the record."
		return nil
	})
	if err != nil {
		return LearnerCertificatesView{}, err
	}
	return out, nil
}

// VerifyCertificate is the anonymous verification path. It returns only the
// minimal public projection; an unknown token is a 200 not_found state.
func (s *Service) VerifyCertificate(ctx context.Context, token string) (domain.CertificatePublic, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 128 {
		return domain.CertificatePublic{Found: false, State: "not_found"}, nil
	}
	var out domain.CertificatePublic
	err := s.tx.Do(ctx, db.Scope{}, func(exec db.Executor) error {
		found, err := s.repos.For(exec).Certificates().Verify(ctx, token)
		if err != nil {
			return err
		}
		if found == nil {
			out = domain.CertificatePublic{Found: false, State: "not_found"}
			return nil
		}
		out = *found
		out.Found = true
		return nil
	})
	if err != nil {
		return domain.CertificatePublic{}, err
	}
	return out, nil
}

func newVerificationToken() (string, error) {
	buf := make([]byte, 15)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)
	return "VERIFY-" + strings.ToUpper(encoded), nil
}

func ptrTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

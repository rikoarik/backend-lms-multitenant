package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// GroundingChunk is one authorized lesson of a published course version,
// flattened for the AI tutor. It carries no tenant secret and no unpublished
// draft content.
type GroundingChunk struct {
	LessonID uuid.UUID
	Ref      string
	Title    string
	Locator  string
	Text     string
}

// CourseGrounding reads the published content of one course for the AI tutor.
// Access is either an authoring grant (staff) or an active enrollment in an
// offering of that course; anything else is denied. Only the current published
// version is used for staff; learners use the version pinned to their offering.
func (s *Service) CourseGrounding(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID) ([]GroundingChunk, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	staff := domain.CanManageOfferings(access.Role)
	var out []GroundingChunk
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		c, err := repos.Courses().Get(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		var version *domain.Version
		if staff {
			if c.CurrentVersionID == nil {
				return apperror.New(apperror.CodeConflict, "the course has no published version")
			}
			version, err = repos.Versions().Get(ctx, access.TenantID, *c.CurrentVersionID)
		} else {
			enrollments, listErr := repos.Enrollments().ListForLearner(ctx, access.TenantID, actor.UserID)
			if listErr != nil {
				return listErr
			}
			for _, enrollment := range enrollments {
				if enrollment.State != domain.EnrollmentEnrolled {
					continue
				}
				offering, getErr := repos.Offerings().Get(ctx, access.TenantID, enrollment.OfferingID)
				if getErr != nil {
					return getErr
				}
				if offering.CourseID != courseID {
					continue
				}
				count, countErr := repos.Enrollments().CountByState(ctx, access.TenantID, offering.ID, domain.EnrollmentEnrolled)
				if countErr != nil {
					return countErr
				}
				status := domain.DerivedStatus(*offering, count, s.now())
				if status == domain.OfferingClosed || status == domain.OfferingCanceled {
					continue
				}
				candidate, versionErr := offeringVersion(ctx, repos, access.TenantID, offering)
				if versionErr != nil {
					return versionErr
				}
				if version != nil && version.ID != candidate.ID {
					return apperror.New(apperror.CodeConflict, "tutor needs an offering when enrollments use different course versions")
				}
				version = candidate
			}
			if version == nil {
				return apperror.New(apperror.CodeDenied, "the tutor only answers from a course you are enrolled in")
			}
		}
		if err != nil {
			return err
		}
		for _, section := range version.Content.Sections {
			for _, lesson := range section.Lessons {
				text := groundingText(lesson)
				if text == "" {
					continue
				}
				out = append(out, GroundingChunk{
					LessonID: lesson.ID,
					Ref:      lesson.ID.String(),
					Title:    lesson.Title,
					Locator:  section.Title,
					Text:     text,
				})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// groundingText concatenates the readable text of one lesson. Media assets and
// embeds are not fetched here; only authored text is available to the tutor.
func groundingText(lesson domain.VersionLesson) string {
	var b strings.Builder
	if t := strings.TrimSpace(lesson.Title); t != "" {
		b.WriteString(t)
	}
	if n := strings.TrimSpace(lesson.Note); n != "" {
		b.WriteString("\n")
		b.WriteString(n)
	}
	for _, block := range lesson.Blocks {
		for _, part := range []string{block.Title, block.Body, block.Alt, block.Captions} {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			b.WriteString("\n")
			b.WriteString(part)
		}
	}
	return strings.TrimSpace(b.String())
}

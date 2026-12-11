package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type publishStore struct {
	Repos
	CourseRepo
	current   domain.Course
	reads     int
	written   *domain.Version
	currentID uuid.UUID
	stale     bool
}

func (s *publishStore) For(db.Executor) Repos { return s }
func (s *publishStore) Courses() CourseRepo   { return s }
func (s *publishStore) Versions() VersionRepo { return publishVersions{s} }
func (s *publishStore) GetForUpdate(context.Context, uuid.UUID, uuid.UUID) (*domain.Course, error) {
	s.reads++
	if s.stale && s.reads == 2 {
		s.current.DraftRevision++
		s.current.Objective = "A different revision"
	}
	out := s.current
	return &out, nil
}
func (s *publishStore) SetCurrentVersion(_ context.Context, _, _, id uuid.UUID, _ time.Time) error {
	s.currentID = id
	return nil
}

type publishVersions struct{ s *publishStore }

func (v publishVersions) Create(_ context.Context, version *domain.Version) error {
	copy := *version
	v.s.written = &copy
	return nil
}
func (publishVersions) Get(context.Context, uuid.UUID, uuid.UUID) (*domain.Version, error) {
	panic("unexpected version lookup")
}
func (publishVersions) ListForCourse(context.Context, uuid.UUID, uuid.UUID) ([]domain.Version, error) {
	panic("unexpected version list")
}
func (publishVersions) MaxVersion(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	return 2, nil
}
func (publishVersions) SupersedeOthers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func TestPublishUsesTheValidatedDraftRevision(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stale bool
	}{
		{name: "unchanged draft is published"},
		{name: "changed draft must be reviewed again", stale: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor, access := ownerAccess()
			store := &publishStore{
				stale: tc.stale,
				current: domain.Course{
					ID: uuid.New(), TenantID: access.TenantID, Title: "Course title", Objective: "Original objective",
					Locale: "en", Visibility: domain.VisibilityPrivate, Status: domain.CourseDraft, DraftRevision: 7,
					Sections: []domain.Section{{Title: "Introduction", Lessons: []domain.Lesson{{
						Title: "Lesson", Kind: domain.LessonContent, Blocks: []domain.Block{{Kind: domain.BlockParagraph, Body: "Text"}},
					}}}},
				},
			}
			tx := &countingTransactor{guard: &scopeGuard{t: t}}
			svc := NewService(store, tx, nil, nil, nil, openGate{})
			got, err := svc.Publish(context.Background(), actor, access, store.current.ID, "Initial publication", true)
			if store.reads != 2 || tx.calls != 2 {
				t.Fatalf("expected a locked draft read in both transactions: reads=%d transactions=%d err=%v", store.reads, tx.calls, err)
			}
			if tc.stale {
				if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeConflict || store.written != nil || store.currentID != uuid.Nil {
					t.Fatalf("changed draft should not be published: %v", err)
				}
				return
			}
			if err != nil || store.written == nil || got.Version.ID != store.currentID ||
				store.written.Version != 3 || store.written.Content.Objective != "Original objective" {
				t.Fatalf("validated draft not published: %v", err)
			}
		})
	}
}

package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// DirectoryEntry is the minimal identity another module needs to render a
// display name. It intentionally carries no credentials or account flags.
type DirectoryEntry struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
}

// FindDirectoryByIDs resolves many member identities in a single round trip
// inside the caller's tenant-scoped transaction.
//
// It exists so read paths can stop issuing one transaction per owner or
// learner. It selects only directory columns, and it is a free function
// rather than a method on UserRepo so it stays independent of the user
// projection used by authentication (see REPORT.md, finding P-01).
// Soft-deleted rows are excluded so a name never resolves from a deleted
// account. Unknown ids are simply absent from the result; callers must
// tolerate that.
func FindDirectoryByIDs(ctx context.Context, exec db.Executor, ids []uuid.UUID) ([]DirectoryEntry, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const q = `SELECT id, email, display_name FROM users WHERE id = ANY($1) AND deleted_at IS NULL`
	rows, err := exec.Query(ctx, q, ids)
	if err != nil {
		return nil, mapErr(err, "users not found")
	}
	defer rows.Close()
	out := make([]DirectoryEntry, 0, len(ids))
	for rows.Next() {
		var e DirectoryEntry
		if err := rows.Scan(&e.ID, &e.Email, &e.DisplayName); err != nil {
			return nil, mapErr(err, "users not found")
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr(err, "users not found")
	}
	return out, nil
}

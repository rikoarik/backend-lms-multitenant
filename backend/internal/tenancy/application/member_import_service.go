package application

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// MaxImportRows bounds one bulk import. A larger file must be split so a single
// request cannot hold one connection for an unbounded batch.
const MaxImportRows = 500

// ImportMemberRow is one CSV data row as the members preview shows it.
type ImportMemberRow struct {
	Name   string
	Email  string
	Role   string
	Branch string
}

// Row outcome codes are stable machine values beside the human message.
const (
	ImportCreated            = "created"
	ImportSkipped            = "skipped"
	ImportFailed             = "failed"
	codeInvalidEmail         = "invalid_email"
	codeInvalidRole          = "invalid_role"
	codeDuplicateInFile      = "duplicate_in_file"
	codeAlreadyMember        = "already_member"
	codeInvitationPending    = "invitation_pending"
	codeBranchNotSupported   = "branch_not_supported"
	codeRoleExceedsCeiling   = "role_exceeds_ceiling"
	codeInvitationNotCreated = "invitation_not_created"
)

// ImportRowOutcome is the per-row report the screen renders. InvitationID is
// present only for a created row; a bulk import never returns a raw token.
type ImportRowOutcome struct {
	Row          int
	Email        string
	Name         string
	Status       string
	Code         string
	Message      string
	InvitationID *uuid.UUID
}

// ImportMembersInput is a parsed CSV batch. Parsing happens in the adapter, so
// the use case never receives a file handle.
type ImportMembersInput struct {
	TenantID      uuid.UUID
	FileName      string
	Rows          []ImportMemberRow
	Actor         authn.Actor
	CorrelationID string
}

// ImportMembersOutput reports what happened to every row.
type ImportMembersOutput struct {
	FileName string
	Rows     []ImportRowOutcome
	Created  int
	Skipped  int
	Failed   int
	Notes    []string
}

func failedRow(row int, email, name, code, message string) ImportRowOutcome {
	return ImportRowOutcome{Row: row, Email: email, Name: name, Status: ImportFailed, Code: code, Message: message}
}

// ImportMembers records one invitation per valid CSV row.
//
// Decisions recorded here:
//   - every row is reported; a row-level problem never hides the rest;
//   - duplicates, existing members and pending invitations are *skipped*, not
//     failed, because the person already has the intended state;
//   - the batch runs in a single transaction, so a database failure rolls the
//     whole file back instead of leaving a half-imported roster;
//   - invitations are recorded but no email is sent and no token is returned in
//     bulk: the mail provider is not connected, and a single-use token must
//     reach its recipient, which a batch response cannot do safely.
func (s *TenantService) ImportMembers(ctx context.Context, in ImportMembersInput) (*ImportMembersOutput, error) {
	if in.Actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if in.TenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if len(in.Rows) == 0 {
		return nil, apperror.New(apperror.CodeValidation, "rows required")
	}
	if len(in.Rows) > MaxImportRows {
		return nil, apperror.New(apperror.CodeValidation, "import at most "+strconv.Itoa(MaxImportRows)+" rows per request")
	}
	fileName := strings.TrimSpace(in.FileName)
	if len(fileName) > 200 {
		return nil, apperror.New(apperror.CodeValidation, "fileName must be at most 200 characters")
	}

	now := s.clock.Now()
	out := &ImportMembersOutput{FileName: fileName}
	// Static validation happens before the transaction: a malformed row is a
	// report line, never a reason to touch the database.
	staticFailures := make(map[int]ImportRowOutcome)
	for i, row := range in.Rows {
		rowNo := i + 1
		email := strings.ToLower(strings.TrimSpace(row.Email))
		name := strings.TrimSpace(row.Name)
		if err := validateInviteEmail(email); err != nil {
			staticFailures[rowNo] = failedRow(rowNo, email, name, codeInvalidEmail, "email is invalid")
			continue
		}
		role := strings.TrimSpace(row.Role)
		if role == "" {
			staticFailures[rowNo] = failedRow(rowNo, email, name, codeInvalidRole, "role is required")
			continue
		}
		if err := tenancyDomain.ValidateInvitableRole(role); err != nil {
			staticFailures[rowNo] = failedRow(rowNo, email, name, codeInvalidRole, err.Error())
			continue
		}
		if strings.TrimSpace(row.Branch) != "" {
			staticFailures[rowNo] = failedRow(
				rowNo, email, name, codeBranchNotSupported,
				"branch assignment is not carried by an invitation; remove the branch value or invite individually",
			)
		}
	}

	err := s.tx.Do(ctx, db.Scope{TenantID: in.TenantID, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		m, merr := repos.Memberships().FindByTenantAndUser(ctx, in.TenantID, in.Actor.UserID)
		if merr != nil {
			return apperror.New(apperror.CodeDenied, "tenant access denied")
		}
		if err := tenancyDomain.CanImportMembers(m); err != nil {
			return err
		}
		// Invitations have no branch scope, so a branch administrator cannot
		// safely use this tenant-wide import path.
		if m.Role == tenancyDomain.RoleBranchAdmin {
			return apperror.New(apperror.CodeDenied, "branch-scoped import is not supported")
		}

		members, lerr := repos.Memberships().ListByTenant(ctx, in.TenantID)
		if lerr != nil {
			return lerr
		}
		memberEmails := make(map[string]bool, len(members))
		for _, member := range members {
			memberEmails[strings.ToLower(member.Email)] = true
		}
		invites, ierr := repos.Invitations().ListByTenant(ctx, in.TenantID)
		if ierr != nil {
			return ierr
		}
		pending := pendingInvitationEmails(invites, now)

		seen := make(map[string]bool, len(in.Rows))
		for i, row := range in.Rows {
			rowNo := i + 1
			email := strings.ToLower(strings.TrimSpace(row.Email))
			name := strings.TrimSpace(row.Name)
			if staticFailure, ok := staticFailures[rowNo]; ok {
				out.Rows = append(out.Rows, staticFailure)
				out.Failed++
				continue
			}
			if seen[email] {
				out.Rows = append(out.Rows, ImportRowOutcome{
					Row: rowNo, Email: email, Name: name, Status: ImportSkipped,
					Code: codeDuplicateInFile, Message: "the same email appears earlier in this file",
				})
				out.Skipped++
				continue
			}
			seen[email] = true
			if memberEmails[email] {
				out.Rows = append(out.Rows, ImportRowOutcome{
					Row: rowNo, Email: email, Name: name, Status: ImportSkipped,
					Code: codeAlreadyMember, Message: "this email already belongs to a membership in the workspace",
				})
				out.Skipped++
				continue
			}
			if pending[email] {
				out.Rows = append(out.Rows, ImportRowOutcome{
					Row: rowNo, Email: email, Name: name, Status: ImportSkipped,
					Code: codeInvitationPending, Message: "an unaccepted invitation already exists for this email",
				})
				out.Skipped++
				continue
			}
			role := strings.TrimSpace(row.Role)
			if err := tenancyDomain.CanGrantRoleThroughImport(m.Role, role); err != nil {
				out.Rows = append(out.Rows, failedRow(rowNo, email, name, codeRoleExceedsCeiling, err.Error()))
				out.Failed++
				continue
			}
			// The raw token is intentionally discarded: a bulk response must never
			// carry single-use tokens.
			_, hash, terr := generateInviteToken()
			if terr != nil {
				return terr
			}
			inv := &tenancyDomain.Invitation{
				ID:        uuid.New(),
				TenantID:  in.TenantID,
				Email:     email,
				Role:      role,
				TokenHash: hash,
				ExpiresAt: now.Add(InvitationTTL),
				CreatedBy: &in.Actor.UserID,
				CreatedAt: now,
			}
			if verr := tenancyDomain.ValidateInvitation(inv); verr != nil {
				out.Rows = append(out.Rows, failedRow(rowNo, email, name, codeInvitationNotCreated, verr.Error()))
				out.Failed++
				continue
			}
			if cerr := repos.Invitations().Create(ctx, inv); cerr != nil {
				// PostgreSQL aborts the transaction on a failed statement, so the
				// batch cannot continue past a write error. The per-row checks above
				// catch the normal duplicates; this only fires for a race or an
				// infrastructure fault, and then the whole file rolls back.
				return cerr
			}
			if perr := repos.Outbox().PublishMemberInvited(ctx, in.TenantID, inv.ID, email, in.Actor.UserID.String(), in.CorrelationID); perr != nil {
				return perr
			}
			id := inv.ID
			out.Rows = append(out.Rows, ImportRowOutcome{
				Row: rowNo, Email: email, Name: name, Status: ImportCreated,
				Message: "invitation recorded and awaiting acceptance", InvitationID: &id,
			})
			out.Created++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Notes = []string{
		"Invitations are recorded as pending acceptance. No email was sent because the mail provider is not connected.",
		"Bulk import never returns a single-use token: a token must reach the invitee directly. Use the single invitation endpoint while the provider is pending.",
		"CSV display names are not stored: a membership binds to the person's account profile, and an invitation carries only the email and role.",
		"Row problems are reported individually; a database failure rolls back the whole file so a roster is never half-imported.",
	}
	return out, nil
}

func pendingInvitationEmails(invites []tenancyDomain.Invitation, now time.Time) map[string]bool {
	out := make(map[string]bool, len(invites))
	for _, inv := range invites {
		if inv.AcceptedAt != nil || inv.IsExpired(now) {
			continue
		}
		out[strings.ToLower(inv.Email)] = true
	}
	return out
}

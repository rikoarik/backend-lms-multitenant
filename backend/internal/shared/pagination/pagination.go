// Package pagination defines bounded page requests and opaque cursors.
// Cursor values are base64-encoded offsets; no tenant/resource ids leak in cursors.
package pagination

import (
	"encoding/base64"
	"strconv"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// Request is a validated page request.
type Request struct {
	Limit  int
	Cursor string
}

// Parse validates limit/cursor from transport input.
func Parse(limit int, cursor string) (Request, error) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		return Request{}, apperror.New(apperror.CodeValidation, "page limit exceeds maximum 100")
	}
	if cursor != "" {
		if _, err := DecodeCursor(cursor); err != nil {
			return Request{}, err
		}
	}
	return Request{Limit: limit, Cursor: cursor}, nil
}

// Offset decodes the cursor to a row offset (v1: numeric offset only).
func (r Request) Offset() int {
	off, err := DecodeCursor(r.Cursor)
	if err != nil || r.Cursor == "" {
		return 0
	}
	return off
}

// EncodeCursor builds an opaque cursor for the next page.
func EncodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(offset)))
}

// DecodeCursor parses an opaque cursor.
func DecodeCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, apperror.New(apperror.CodeValidation, "invalid page cursor")
	}
	s := string(raw)
	if len(s) < 3 || s[:2] != "o:" {
		return 0, apperror.New(apperror.CodeValidation, "invalid page cursor")
	}
	n, err := strconv.Atoi(s[2:])
	if err != nil || n < 0 {
		return 0, apperror.New(apperror.CodeValidation, "invalid page cursor")
	}
	return n, nil
}

// Response is a page envelope.
type Response[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
}

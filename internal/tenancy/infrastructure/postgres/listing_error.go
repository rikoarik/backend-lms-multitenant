package postgres

import (
	"errors"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/jackc/pgx/v5/pgconn"
)

func listingError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42501" {
		return apperror.New(apperror.CodeDenied, "workspace access denied")
	}
	return err
}

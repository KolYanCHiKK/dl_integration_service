package pgerror

import (
	"errors"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

func ParsePgErrorDuplicatePrimaryKeyID(err error, primaryConstraintName string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation && pgErr.ConstraintName == primaryConstraintName {
		return DuplicatePrimaryKey
	}

	return err
}

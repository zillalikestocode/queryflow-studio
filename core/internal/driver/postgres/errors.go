package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const (
	sqlstateConnectionFailure      = "08006"
	sqlstateConnectionDoesNotExist = "08003"
	sqlstateNotNullViolation       = "23502"
	sqlstateForeignKeyViolation    = "23503"
	sqlstateUniqueViolation        = "23505"
	sqlstateCheckViolation         = "23514"
	sqlstateExclusionViolation     = "23P01"
	sqlstateReadOnlyTransaction    = "25006"
	sqlstateInvalidPassword        = "28P01"
	sqlstateInvalidCatalogName     = "3D000"
	sqlstateInsufficientPrivilege  = "42501"
	sqlstateUndefinedColumn        = "42703"
	sqlstateUndefinedTable         = "42P01"
	sqlstateQueryCanceled          = "57014"
)

func mapError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		return driver.Wrap(driver.CodeCanceled, err, "the query was canceled")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return driver.Wrap(driver.CodeTimeout, err, "the query exceeded its deadline")
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		mapped := driver.Wrap(codeForSQLState(pgErr.Code), err, "%s", pgErr.Message)
		mapped.Details = detailsOf(pgErr)
		return mapped
	}

	var connErr *pgconn.ConnectError
	if errors.As(err, &connErr) {
		return driver.Wrap(driver.CodeConnectFailed, err, "could not connect to the database")
	}

	return driver.Wrap(driver.CodeQueryFailed, err, "the query failed")
}

func codeForSQLState(state string) string {
	switch state {
	case sqlstateReadOnlyTransaction:
		return driver.CodeReadOnlyViolation
	case sqlstateQueryCanceled:
		return driver.CodeTimeout
	case sqlstateUndefinedTable:
		return driver.CodeUnknownTable
	case sqlstateUndefinedColumn:
		return driver.CodeUnknownColumn
	case sqlstateInvalidPassword, sqlstateInvalidCatalogName:
		return driver.CodeConnectFailed
	case sqlstateConnectionFailure, sqlstateConnectionDoesNotExist:
		return driver.CodeNotConnected
	case sqlstateInsufficientPrivilege:
		return driver.CodePermissionDenied
	case sqlstateNotNullViolation,
		sqlstateForeignKeyViolation,
		sqlstateUniqueViolation,
		sqlstateCheckViolation,
		sqlstateExclusionViolation:
		return driver.CodeConstraintViolation
	}

	switch {
	case strings.HasPrefix(state, "08"):
		return driver.CodeNotConnected
	case strings.HasPrefix(state, "23"):
		return driver.CodeConstraintViolation
	case strings.HasPrefix(state, "28"):
		return driver.CodeConnectFailed
	}

	return driver.CodeQueryFailed
}

func detailsOf(pgErr *pgconn.PgError) map[string]any {
	details := map[string]any{"sqlstate": pgErr.Code}

	if pgErr.Detail != "" {
		details["detail"] = pgErr.Detail
	}
	if pgErr.Hint != "" {
		details["hint"] = pgErr.Hint
	}
	if pgErr.ConstraintName != "" {
		details["constraint"] = pgErr.ConstraintName
	}
	if pgErr.SchemaName != "" {
		details["schema"] = pgErr.SchemaName
	}
	if pgErr.TableName != "" {
		details["table"] = pgErr.TableName
	}
	if pgErr.ColumnName != "" {
		details["column"] = pgErr.ColumnName
	}
	if pgErr.Position > 0 {
		details["position"] = pgErr.Position
	}

	return details
}

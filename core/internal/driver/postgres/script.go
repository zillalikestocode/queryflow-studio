package postgres

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func executeScript(ctx context.Context, conn *pgxpool.Conn, stmt driver.Statement, maxRows int, started time.Time) (*domain.ResultSet, error) {
	// A read-only guard is its own transaction, so it cannot be applied inside
	// a user's open one: BEGIN would no-op and the deferred Rollback would
	// discard their pending work.
	if stmt.ReadOnly && txStateOf(conn) == driver.TxNone {
		tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return nil, mapError(err)
		}
		defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	}

	reader := conn.Conn().PgConn().Exec(ctx, stmt.SQL)

	result := &domain.ResultSet{
		Columns:      []domain.ResultColumn{},
		Rows:         [][]any{},
		RowsAffected: -1,
	}

	var affected int64
	var sawRows bool

	for reader.NextResult() {
		result.Statements++

		set, err := readResult(reader.ResultReader(), maxRows)
		if err != nil {
			_ = reader.Close()
			return nil, err
		}

		if len(set.Columns) > 0 {
			result.Columns = set.Columns
			result.Rows = set.Rows
			result.Truncated = set.Truncated
			sawRows = true
		} else if set.RowsAffected >= 0 {
			affected += set.RowsAffected
		}
	}

	if err := reader.Close(); err != nil {
		return nil, mapError(err)
	}

	if !sawRows {
		result.RowsAffected = affected
	}

	result.DurationMS = time.Since(started).Milliseconds()

	return result, nil
}

func readResult(reader *pgconn.ResultReader, maxRows int) (*domain.ResultSet, error) {
	fields := reader.FieldDescriptions()

	set := &domain.ResultSet{
		Columns:      columnsOf(fields),
		Rows:         [][]any{},
		RowsAffected: -1,
	}

	for reader.NextRow() {
		if len(set.Rows) == maxRows {
			set.Truncated = true
			break
		}

		raw := reader.Values()
		decoded := make([]any, len(raw))

		for i, value := range raw {
			field := fields[i]

			converted, err := decodeRaw(field.DataTypeOID, field.Format, value)
			if err != nil {
				return nil, mapError(err)
			}
			decoded[i] = normalizeValue(converted)
		}

		set.Rows = append(set.Rows, decoded)
	}

	tag, err := reader.Close()
	if err != nil {
		return nil, mapError(err)
	}

	if !set.Truncated && !tag.Select() {
		set.RowsAffected = tag.RowsAffected()
	}

	return set, nil
}

func decodeRaw(oid uint32, format int16, src []byte) (any, error) {
	if src == nil {
		return nil, nil
	}

	resolved, ok := typeMap.TypeForOID(oid)
	if !ok {
		return string(src), nil
	}

	return resolved.Codec.DecodeValue(typeMap, oid, format, slices.Clone(src))
}

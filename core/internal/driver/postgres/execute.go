package postgres

import (
	"context"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const defaultMaxRows = 1000

var typeMap = pgtype.NewMap()

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (c *Conn) Execute(ctx context.Context, stmt driver.Statement) (*domain.ResultSet, error) {
	if c.closed.Load() {
		return nil, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}

	pooled, err := c.pool.Acquire(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	defer pooled.Release()

	return executeOn(ctx, pooled, stmt)
}

func executeOn(ctx context.Context, conn *pgxpool.Conn, stmt driver.Statement) (*domain.ResultSet, error) {
	if strings.TrimSpace(stmt.SQL) == "" {
		return nil, driver.Errf(driver.CodeQueryFailed, "the statement is empty")
	}

	maxRows := stmt.MaxRows
	if maxRows <= 0 {
		maxRows = defaultMaxRows
	}

	started := time.Now()

	if len(stmt.Args) > 0 {
		return executeParameterised(ctx, conn, stmt, maxRows, started)
	}

	return executeScript(ctx, conn, stmt, maxRows, started)
}

func executeParameterised(ctx context.Context, conn *pgxpool.Conn, stmt driver.Statement, maxRows int, started time.Time) (*domain.ResultSet, error) {
	if !stmt.ReadOnly || txStateOf(conn) != driver.TxNone {
		return collectRows(ctx, conn, stmt, maxRows, started)
	}

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	return collectRows(ctx, tx, stmt, maxRows, started)
}

func collectRows(ctx context.Context, q querier, stmt driver.Statement, maxRows int, started time.Time) (*domain.ResultSet, error) {
	rows, err := q.Query(ctx, stmt.SQL, stmt.Args...)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()

	result := &domain.ResultSet{
		Columns:      columnsOf(rows.FieldDescriptions()),
		Rows:         [][]any{},
		RowsAffected: -1,
	}

	for rows.Next() {
		if len(result.Rows) == maxRows {
			result.Truncated = true
			break
		}

		values, err := rows.Values()
		if err != nil {
			return nil, mapError(err)
		}

		normalized := make([]any, len(values))
		for i, value := range values {
			normalized[i] = normalizeValue(value)
		}

		result.Rows = append(result.Rows, normalized)
	}

	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}

	if !result.Truncated {
		if tag := rows.CommandTag(); !tag.Select() {
			result.RowsAffected = tag.RowsAffected()
		}
	}

	result.DurationMS = time.Since(started).Milliseconds()

	return result, nil
}

func columnsOf(fields []pgconn.FieldDescription) []domain.ResultColumn {
	columns := make([]domain.ResultColumn, len(fields))
	for i, field := range fields {
		columns[i] = domain.ResultColumn{
			Name:     field.Name,
			DataType: typeNameForOID(field.DataTypeOID),
		}
	}
	return columns
}

func typeNameForOID(oid uint32) string {
	if resolved, ok := typeMap.TypeForOID(oid); ok {
		return resolved.Name
	}
	return "oid:" + strconv.FormatUint(uint64(oid), 10)
}

func normalizeValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case [16]byte:
		return formatUUID(typed)
	case pgtype.Numeric:
		return normalizeNumeric(typed)
	default:
		return value
	}
}

func normalizeNumeric(numeric pgtype.Numeric) any {
	if !numeric.Valid {
		return nil
	}
	if numeric.NaN {
		return "NaN"
	}
	if numeric.InfinityModifier != pgtype.Finite {
		return numeric.InfinityModifier.String()
	}

	text, err := numeric.MarshalJSON()
	if err != nil {
		return nil
	}

	return strings.Trim(string(text), `"`)
}

func formatUUID(raw [16]byte) string {
	var out [36]byte
	hex.Encode(out[0:8], raw[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], raw[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], raw[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], raw[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], raw[10:16])
	return string(out[:])
}

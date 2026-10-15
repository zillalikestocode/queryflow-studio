package postgres

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func (c *Conn) UpdateRow(ctx context.Context, ref domain.TableRef, key []domain.ColumnValue, set map[string]any) (int64, error) {
	if c.closed.Load() {
		return 0, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}

	pooled, err := c.pool.Acquire(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	defer pooled.Release()

	return updateRowOn(ctx, pooled, ref, key, set)
}

func updateRowOn(ctx context.Context, conn *pgxpool.Conn, ref domain.TableRef, key []domain.ColumnValue, set map[string]any) (int64, error) {
	if len(set) == 0 {
		return 0, driver.Errf(driver.CodeInvalidRequest, "no columns to update")
	}

	qualified, err := quoteRef(ref.Schema, ref.Name)
	if err != nil {
		return 0, err
	}

	shape, err := describeTable(ctx, conn, qualified)
	if err != nil {
		return 0, err
	}

	if err := checkKeyIdentifiesOneRow(shape, key, qualified); err != nil {
		return 0, err
	}

	assignments, args, err := buildAssignments(shape, set)
	if err != nil {
		return 0, err
	}

	predicates, args, err := buildPredicates(key, args)
	if err != nil {
		return 0, err
	}

	sql := "UPDATE " + qualified +
		" SET " + strings.Join(assignments, ", ") +
		" WHERE " + strings.Join(predicates, " AND ")

	tag, err := conn.Exec(ctx, sql, args...)
	if err != nil {
		return 0, mapError(err)
	}

	affected := tag.RowsAffected()

	switch {
	case affected == 0:
		return 0, driver.Errf(driver.CodeNotFound,
			"no row matched — it may have been changed or deleted since it was loaded")
	case affected > 1:
		return affected, driver.Errf(driver.CodeAmbiguousUpdate,
			"the key matched %d rows; refusing to report a single-row edit", affected)
	}

	return affected, nil
}

// checkKeyIdentifiesOneRow refuses anything that is not exactly the primary
// key. Updating by an arbitrary column would silently rewrite every row that
// happens to share the value, which is the failure mode a data grid must never
// have.
func checkKeyIdentifiesOneRow(shape tableShape, key []domain.ColumnValue, qualified string) error {
	if len(shape.primaryKey) == 0 {
		return driver.Errf(driver.CodeNoPrimaryKey,
			"%s has no primary key, so a single row cannot be addressed", qualified)
	}
	if len(key) == 0 {
		return driver.Errf(driver.CodeInvalidRequest, "no key columns supplied")
	}

	named := make([]string, 0, len(key))
	for _, part := range key {
		if !slices.Contains(shape.columns, part.Column) {
			return driver.Errf(driver.CodeUnknownColumn, "no column named %q on %s", part.Column, qualified)
		}
		named = append(named, part.Column)
	}

	wanted := slices.Clone(shape.primaryKey)
	sort.Strings(wanted)
	sort.Strings(named)

	if !slices.Equal(wanted, named) {
		return driver.Errf(driver.CodeInvalidRequest,
			"the key must be exactly the primary key (%s), got (%s)",
			strings.Join(shape.primaryKey, ", "), strings.Join(named, ", "))
	}

	return nil
}

func buildAssignments(shape tableShape, set map[string]any) ([]string, []any, error) {
	// Sorted so the generated SQL is deterministic for a given input, which
	// makes it testable and lets the server reuse a prepared plan.
	columns := make([]string, 0, len(set))
	for column := range set {
		columns = append(columns, column)
	}
	sort.Strings(columns)

	assignments := make([]string, 0, len(columns))
	args := make([]any, 0, len(columns))

	for _, column := range columns {
		if !slices.Contains(shape.columns, column) {
			return nil, nil, driver.Errf(driver.CodeUnknownColumn, "no column named %q", column)
		}

		quoted, err := quoteIdent(column)
		if err != nil {
			return nil, nil, err
		}

		args = append(args, set[column])
		assignments = append(assignments, quoted+" = $"+strconv.Itoa(len(args)))
	}

	return assignments, args, nil
}

func buildPredicates(key []domain.ColumnValue, args []any) ([]string, []any, error) {
	predicates := make([]string, 0, len(key))

	for _, part := range key {
		quoted, err := quoteIdent(part.Column)
		if err != nil {
			return nil, nil, err
		}

		// A NULL key cannot match with `=`, and a primary key column is never
		// NULL, so this can only mean the caller lost the value.
		if part.Value == nil {
			return nil, nil, driver.Errf(driver.CodeInvalidRequest,
				"key column %q has no value", part.Column)
		}

		args = append(args, part.Value)
		predicates = append(predicates, quoted+" = $"+strconv.Itoa(len(args)))
	}

	return predicates, args, nil
}

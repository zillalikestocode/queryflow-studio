package postgres

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const (
	defaultPageSize = 100
	maxPageSize     = 5000
)

const tableShapeQuery = `
	SELECT a.attname,
	       (i.indrelid IS NOT NULL) AS is_primary_key
	FROM pg_attribute a
	LEFT JOIN pg_index i
	  ON i.indrelid = a.attrelid
	 AND i.indisprimary
	 AND a.attnum = ANY(i.indkey)
	WHERE a.attrelid = to_regclass($1)::oid
	  AND a.attnum > 0
	  AND NOT a.attisdropped
	ORDER BY a.attnum`

type tableShape struct {
	columns    []string
	primaryKey []string
}

func (c *Conn) FetchRows(ctx context.Context, ref domain.TableRef, page domain.Page) (*domain.ResultSet, error) {
	if c.closed.Load() {
		return nil, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}

	pooled, err := c.pool.Acquire(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	defer pooled.Release()

	return fetchRowsOn(ctx, pooled, ref, page)
}

var _ driver.PageBuilder = (*Conn)(nil)

// PageStatement builds the query the pager would run, without a LIMIT — an
// export wants every row the same filters select.
func (c *Conn) PageStatement(ctx context.Context, ref domain.TableRef, page domain.Page) (driver.Statement, error) {
	if c.closed.Load() {
		return driver.Statement{}, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}

	pooled, err := c.pool.Acquire(ctx)
	if err != nil {
		return driver.Statement{}, mapError(err)
	}
	defer pooled.Release()

	qualified, err := quoteRef(ref.Schema, ref.Name)
	if err != nil {
		return driver.Statement{}, err
	}

	shape, err := describeTable(ctx, pooled, qualified)
	if err != nil {
		return driver.Statement{}, err
	}

	order, err := orderClause(page, shape, qualified)
	if err != nil {
		return driver.Statement{}, err
	}

	where, args, err := whereClause(page.Filter, shape, qualified)
	if err != nil {
		return driver.Statement{}, err
	}

	return driver.Statement{SQL: "SELECT * FROM " + qualified + where + order, Args: args}, nil
}

func fetchRowsOn(ctx context.Context, conn *pgxpool.Conn, ref domain.TableRef, page domain.Page) (*domain.ResultSet, error) {
	qualified, err := quoteRef(ref.Schema, ref.Name)
	if err != nil {
		return nil, err
	}

	shape, err := describeTable(ctx, conn, qualified)
	if err != nil {
		return nil, err
	}

	order, err := orderClause(page, shape, qualified)
	if err != nil {
		return nil, err
	}

	where, args, err := whereClause(page.Filter, shape, qualified)
	if err != nil {
		return nil, err
	}

	limit := page.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}

	offset := page.Offset
	if offset < 0 {
		offset = 0
	}

	sql := "SELECT * FROM " + qualified + where + order +
		" LIMIT $" + strconv.Itoa(len(args)+1) +
		" OFFSET $" + strconv.Itoa(len(args)+2)

	return collectRows(ctx, conn, driver.Statement{
		SQL:  sql,
		Args: append(args, limit+1, offset),
	}, limit, time.Now())
}

func describeTable(ctx context.Context, conn *pgxpool.Conn, qualified string) (tableShape, error) {
	rows, err := conn.Query(ctx, tableShapeQuery, qualified)
	if err != nil {
		return tableShape{}, mapError(err)
	}
	defer rows.Close()

	var shape tableShape
	for rows.Next() {
		var (
			name      string
			isPrimary bool
		)
		if err := rows.Scan(&name, &isPrimary); err != nil {
			return tableShape{}, mapError(err)
		}

		shape.columns = append(shape.columns, name)
		if isPrimary {
			shape.primaryKey = append(shape.primaryKey, name)
		}
	}

	if err := rows.Err(); err != nil {
		return tableShape{}, mapError(err)
	}
	if len(shape.columns) == 0 {
		return tableShape{}, driver.Errf(driver.CodeUnknownTable, "no table or view named %s", qualified)
	}

	return shape, nil
}

// Only these comparisons are expressible. An operator is never interpolated
// from caller input — it is looked up, so an unknown one is rejected rather
// than passed through.
//
// neq is IS DISTINCT FROM rather than <>. In SQL, `col <> 'x'` excludes rows
// where col is NULL, because NULL <> 'x' is NULL rather than true. In a data
// browser "not equal to x" plainly means "everything that isn't x", NULLs
// included, so the operator that treats NULL as a value is the honest one.
var comparisons = map[string]string{
	"eq":    "=",
	"neq":   "IS DISTINCT FROM",
	"lt":    "<",
	"lte":   "<=",
	"gt":    ">",
	"gte":   ">=",
	"like":  "LIKE",
	"ilike": "ILIKE",
}

// Patterns the caller describes rather than writes. The value is escaped
// first, so searching for "100%" looks for a literal percent sign instead of
// matching every row — the same trap as the history search.
var patterns = map[string]func(string) string{
	"contains":   func(v string) string { return "%" + escapeLike(v) + "%" },
	"startswith": func(v string) string { return escapeLike(v) + "%" },
	"endswith":   func(v string) string { return "%" + escapeLike(v) },
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func listValues(value any) ([]any, error) {
	switch typed := value.(type) {
	case []any:
		return typed, nil
	case nil:
		return nil, nil
	default:
		return []any{typed}, nil
	}
}

func whereClause(filters []domain.Filter, shape tableShape, qualified string) (string, []any, error) {
	if len(filters) == 0 {
		return "", nil, nil
	}

	parts := make([]string, 0, len(filters))
	args := make([]any, 0, len(filters))

	for _, filter := range filters {
		if !slices.Contains(shape.columns, filter.Column) {
			return "", nil, driver.Errf(driver.CodeUnknownColumn,
				"no column named %q on %s", filter.Column, qualified)
		}

		quoted, err := quoteIdent(filter.Column)
		if err != nil {
			return "", nil, err
		}

		switch filter.Op {
		case "isnull":
			parts = append(parts, quoted+" IS NULL")
			continue
		case "notnull":
			parts = append(parts, quoted+" IS NOT NULL")
			continue

		case "in", "notin":
			values, err := listValues(filter.Value)
			if err != nil {
				return "", nil, err
			}
			if len(values) == 0 {
				return "", nil, driver.Errf(driver.CodeInvalidRequest,
					"%q needs at least one value", filter.Op)
			}

			// One placeholder per value rather than an array parameter: a
			// scalar coerces into whatever the column is, while a text array
			// would not encode into an int column.
			placeholders := make([]string, len(values))
			for i, value := range values {
				args = append(args, value)
				placeholders[i] = "$" + strconv.Itoa(len(args))
			}

			membership := " IN ("
			if filter.Op == "notin" {
				membership = " NOT IN ("
			}
			parts = append(parts, quoted+membership+strings.Join(placeholders, ", ")+")")
			continue

		case "contains", "startswith", "endswith":
			args = append(args, patterns[filter.Op](fmt.Sprint(filter.Value)))
			parts = append(parts, quoted+"::text ILIKE $"+strconv.Itoa(len(args))+` ESCAPE '\'`)
			continue

		case "notcontains":
			args = append(args, "%"+escapeLike(fmt.Sprint(filter.Value))+"%")
			// A NULL never matches a pattern, so without the OR a row with no
			// value would be excluded from "does not contain" — the opposite
			// of what anyone means by it.
			parts = append(parts, "("+quoted+`::text NOT ILIKE $`+strconv.Itoa(len(args))+
				` ESCAPE '\' OR `+quoted+" IS NULL)")
			continue
		}

		operator, ok := comparisons[filter.Op]
		if !ok {
			return "", nil, driver.Errf(driver.CodeInvalidRequest,
				"unsupported filter operator %q", filter.Op)
		}

		args = append(args, filter.Value)
		parts = append(parts, quoted+" "+operator+" $"+strconv.Itoa(len(args)))
	}

	return " WHERE " + strings.Join(parts, " AND "), args, nil
}

func orderClause(page domain.Page, shape tableShape, qualified string) (string, error) {
	direction := " ASC"
	if page.Desc {
		direction = " DESC"
	}

	if page.SortBy != "" {
		if !slices.Contains(shape.columns, page.SortBy) {
			return "", driver.Errf(driver.CodeUnknownColumn, "no column named %q on %s", page.SortBy, qualified)
		}

		quoted, err := quoteIdent(page.SortBy)
		if err != nil {
			return "", err
		}
		return " ORDER BY " + quoted + direction + " NULLS LAST", nil
	}

	if len(shape.primaryKey) == 0 {
		return "", nil
	}

	parts := make([]string, 0, len(shape.primaryKey))
	for _, name := range shape.primaryKey {
		quoted, err := quoteIdent(name)
		if err != nil {
			return "", err
		}
		parts = append(parts, quoted)
	}

	return " ORDER BY " + strings.Join(parts, ", "), nil
}

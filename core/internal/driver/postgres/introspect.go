package postgres

import (
	"context"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

var introspectedKinds = []string{"r", "p", "v", "m", "f"}

var relkindNames = map[string]string{
	"r": "table",
	"p": "partitioned_table",
	"v": "view",
	"m": "materialized_view",
	"f": "foreign_table",
}

type tableKey struct {
	schema string
	name   string
}

const visibleSchemas = `
	  n.nspname NOT IN ('pg_catalog', 'information_schema')
	  AND n.nspname NOT LIKE 'pg\_toast%'
	  AND n.nspname NOT LIKE 'pg\_temp%'
	  AND has_schema_privilege(n.oid, 'USAGE')`

const tablesQuery = `
	SELECT n.nspname,
	       c.relname,
	       c.relkind::text,
	       c.reltuples::bigint,
	       COALESCE(obj_description(c.oid, 'pg_class'), '')
	FROM pg_class c
	JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE c.relkind::text = ANY($1)
	  AND NOT EXISTS (SELECT 1 FROM pg_inherits i WHERE i.inhrelid = c.oid)
	  AND ` + visibleSchemas + `
	ORDER BY n.nspname, c.relname`

const columnsQuery = `
	SELECT n.nspname,
	       c.relname,
	       a.attname,
	       format_type(a.atttypid, a.atttypmod),
	       NOT a.attnotnull,
	       pg_get_expr(d.adbin, d.adrelid),
	       a.attnum,
	       COALESCE(col_description(c.oid, a.attnum), '')
	FROM pg_attribute a
	JOIN pg_class c ON c.oid = a.attrelid
	JOIN pg_namespace n ON n.oid = c.relnamespace
	LEFT JOIN pg_attrdef d ON d.adrelid = c.oid AND d.adnum = a.attnum
	WHERE a.attnum > 0
	  AND NOT a.attisdropped
	  AND c.relkind::text = ANY($1)
	  AND NOT EXISTS (SELECT 1 FROM pg_inherits i WHERE i.inhrelid = c.oid)
	  AND ` + visibleSchemas + `
	ORDER BY n.nspname, c.relname, a.attnum`

const constraintsQuery = `
	SELECT n.nspname,
	       c.relname,
	       con.contype::text,
	       a.attname,
	       fn.nspname,
	       fc.relname,
	       fa.attname
	FROM pg_constraint con
	JOIN pg_class c ON c.oid = con.conrelid
	JOIN pg_namespace n ON n.oid = c.relnamespace
	JOIN LATERAL unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord) ON TRUE
	JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.attnum
	LEFT JOIN pg_class fc ON fc.oid = con.confrelid
	LEFT JOIN pg_namespace fn ON fn.oid = fc.relnamespace
	LEFT JOIN LATERAL unnest(con.confkey) WITH ORDINALITY AS f(attnum, ord) ON f.ord = k.ord
	LEFT JOIN pg_attribute fa ON fa.attrelid = con.confrelid AND fa.attnum = f.attnum
	WHERE con.contype IN ('p', 'f')
	  AND ` + visibleSchemas

const schemasQuery = `
	SELECT n.nspname
	FROM pg_namespace n
	WHERE ` + visibleSchemas + `
	ORDER BY n.nspname`

const databaseInfoQuery = `SELECT current_database(), current_setting('server_version')`

func (c *Conn) Introspect(ctx context.Context) (*domain.Database, error) {
	if c.closed.Load() {
		return nil, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}

	name, version, err := c.databaseInfo(ctx)
	if err != nil {
		return nil, err
	}

	schemas, err := c.schemaNames(ctx)
	if err != nil {
		return nil, err
	}

	tables, err := c.tableList(ctx)
	if err != nil {
		return nil, err
	}

	columns, err := c.columnsByTable(ctx)
	if err != nil {
		return nil, err
	}

	if err := c.applyConstraints(ctx, columns); err != nil {
		return nil, err
	}

	for i := range tables {
		key := tableKey{schema: tables[i].Schema, name: tables[i].Name}
		tables[i].Columns = columns[key]
	}

	return &domain.Database{
		Name:    name,
		Version: version,
		Schemas: schemas,
		Tables:  tables,
	}, nil
}

func (c *Conn) databaseInfo(ctx context.Context) (string, string, error) {
	var name, version string
	if err := c.pool.QueryRow(ctx, databaseInfoQuery).Scan(&name, &version); err != nil {
		return "", "", mapError(err)
	}
	return name, version, nil
}

func (c *Conn) schemaNames(ctx context.Context) ([]string, error) {
	rows, err := c.pool.Query(ctx, schemasQuery)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()

	schemas := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, mapError(err)
		}
		schemas = append(schemas, name)
	}

	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}
	return schemas, nil
}

func (c *Conn) tableList(ctx context.Context) ([]domain.Table, error) {
	rows, err := c.pool.Query(ctx, tablesQuery, introspectedKinds)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()

	tables := []domain.Table{}
	for rows.Next() {
		var (
			table domain.Table
			kind  string
		)
		if err := rows.Scan(&table.Schema, &table.Name, &kind, &table.RowCount, &table.Comment); err != nil {
			return nil, mapError(err)
		}

		table.Kind = relkindNames[kind]
		table.Columns = []domain.Column{}
		tables = append(tables, table)
	}

	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}
	return tables, nil
}

func (c *Conn) columnsByTable(ctx context.Context) (map[tableKey][]domain.Column, error) {
	rows, err := c.pool.Query(ctx, columnsQuery, introspectedKinds)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()

	columns := map[tableKey][]domain.Column{}
	for rows.Next() {
		var (
			key      tableKey
			column   domain.Column
			position int16
		)
		if err := rows.Scan(
			&key.schema,
			&key.name,
			&column.Name,
			&column.DataType,
			&column.Nullable,
			&column.Default,
			&position,
			&column.Comment,
		); err != nil {
			return nil, mapError(err)
		}

		column.Position = int(position)
		columns[key] = append(columns[key], column)
	}

	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}
	return columns, nil
}

func (c *Conn) applyConstraints(ctx context.Context, columns map[tableKey][]domain.Column) error {
	rows, err := c.pool.Query(ctx, constraintsQuery)
	if err != nil {
		return mapError(err)
	}
	defer rows.Close()

	index := indexColumns(columns)

	for rows.Next() {
		var (
			key                              tableKey
			contype, columnName              string
			refSchema, refTable, refColumnID *string
		)
		if err := rows.Scan(&key.schema, &key.name, &contype, &columnName, &refSchema, &refTable, &refColumnID); err != nil {
			return mapError(err)
		}

		position, ok := index[key][columnName]
		if !ok {
			continue
		}
		column := &columns[key][position]

		switch contype {
		case "p":
			column.IsPrimaryKey = true
		case "f":
			column.IsForeignKey = true
			if refSchema != nil && refTable != nil && refColumnID != nil {
				column.References = &domain.Reference{
					Schema: *refSchema,
					Table:  *refTable,
					Column: *refColumnID,
				}
			}
		}
	}

	return mapError(rows.Err())
}

func indexColumns(columns map[tableKey][]domain.Column) map[tableKey]map[string]int {
	index := make(map[tableKey]map[string]int, len(columns))
	for key, list := range columns {
		positions := make(map[string]int, len(list))
		for i, column := range list {
			positions[column.Name] = i
		}
		index[key] = positions
	}
	return index
}

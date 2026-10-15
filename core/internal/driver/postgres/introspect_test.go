package postgres

import (
	"context"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const fixtureSchema = "qf_introspect_test"

const fixtureDDL = `
DROP SCHEMA IF EXISTS ` + fixtureSchema + ` CASCADE;
CREATE SCHEMA ` + fixtureSchema + `;

CREATE TABLE ` + fixtureSchema + `.parent (
	a int NOT NULL,
	b int NOT NULL,
	PRIMARY KEY (a, b)
);

CREATE TABLE ` + fixtureSchema + `.child (
	id serial PRIMARY KEY,
	x int,
	y int,
	label varchar(255) DEFAULT 'none',
	amount numeric(10,2),
	doomed int,
	FOREIGN KEY (y, x) REFERENCES ` + fixtureSchema + `.parent (a, b)
);

ALTER TABLE ` + fixtureSchema + `.child DROP COLUMN doomed;

COMMENT ON TABLE ` + fixtureSchema + `.child IS 'a child table';
COMMENT ON COLUMN ` + fixtureSchema + `.child.label IS 'a label';

CREATE VIEW ` + fixtureSchema + `.child_view AS SELECT id FROM ` + fixtureSchema + `.child;
`

func introspectFixture(t *testing.T) *domain.Database {
	t.Helper()

	conn := testConn(t)
	ctx := context.Background()

	if _, err := conn.pool.Exec(ctx, fixtureDDL); err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = conn.pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+fixtureSchema+" CASCADE")
	})

	db, err := conn.Introspect(ctx)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}
	return db
}

func findTable(t *testing.T, db *domain.Database, name string) domain.Table {
	t.Helper()

	for _, table := range db.Tables {
		if table.Schema == fixtureSchema && table.Name == name {
			return table
		}
	}
	t.Fatalf("table %q not found in introspection result", name)
	return domain.Table{}
}

func findColumn(t *testing.T, table domain.Table, name string) domain.Column {
	t.Helper()

	for _, column := range table.Columns {
		if column.Name == name {
			return column
		}
	}
	t.Fatalf("column %q not found on %s", name, table.Name)
	return domain.Column{}
}

func TestIntrospectDatabaseInfo(t *testing.T) {
	db := introspectFixture(t)

	if db.Name == "" {
		t.Error("want a database name")
	}
	if db.Version == "" {
		t.Error("want a server version")
	}

	found := false
	for _, schema := range db.Schemas {
		if schema == fixtureSchema {
			found = true
		}
		if schema == "pg_catalog" || schema == "information_schema" {
			t.Errorf("system schema %q must be filtered out", schema)
		}
	}
	if !found {
		t.Errorf("want %q in schemas, got %v", fixtureSchema, db.Schemas)
	}
}

func TestIntrospectSkipsDroppedColumns(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")

	for _, column := range child.Columns {
		if column.Name == "doomed" {
			t.Fatal("a dropped column must not appear")
		}
		if len(column.Name) > 0 && column.Name[0] == '.' {
			t.Fatalf("a dropped column slot leaked through: %q", column.Name)
		}
	}
}

func TestIntrospectExcludesSystemColumns(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")

	for _, column := range child.Columns {
		switch column.Name {
		case "ctid", "xmin", "xmax", "cmin", "cmax", "tableoid":
			t.Fatalf("system column %q must not appear", column.Name)
		}
		if column.Position <= 0 {
			t.Errorf("column %q has a non-positive position %d", column.Name, column.Position)
		}
	}
}

func TestIntrospectKeepsTypeModifiers(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")

	cases := map[string]string{
		"label":  "character varying(255)",
		"amount": "numeric(10,2)",
		"id":     "integer",
	}
	for name, want := range cases {
		if got := findColumn(t, child, name).DataType; got != want {
			t.Errorf("column %s: want type %q, got %q", name, want, got)
		}
	}
}

func TestIntrospectDefaultsAndNullability(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")
	parent := findTable(t, db, "parent")

	label := findColumn(t, child, "label")
	if label.Default == nil {
		t.Fatal("want a default expression on label")
	}
	if !label.Nullable {
		t.Error("label is nullable")
	}

	if findColumn(t, parent, "a").Nullable {
		t.Error("parent.a is NOT NULL")
	}
	if findColumn(t, child, "amount").Default != nil {
		t.Error("amount has no default")
	}
}

func TestIntrospectPrimaryKeys(t *testing.T) {
	db := introspectFixture(t)

	child := findTable(t, db, "child")
	if !findColumn(t, child, "id").IsPrimaryKey {
		t.Error("child.id is the primary key")
	}
	if findColumn(t, child, "label").IsPrimaryKey {
		t.Error("child.label is not part of the primary key")
	}

	parent := findTable(t, db, "parent")
	for _, name := range []string{"a", "b"} {
		if !findColumn(t, parent, name).IsPrimaryKey {
			t.Errorf("parent.%s is part of the composite primary key", name)
		}
	}
}

func TestIntrospectCompositeForeignKeyPairing(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")

	// The fixture declares FOREIGN KEY (y, x) REFERENCES parent (a, b),
	// so the correct pairing is y -> a and x -> b. Pairing by column order
	// rather than by constraint ordinality produces x -> a, which is the
	// bug this test exists to catch.
	want := map[string]string{"y": "a", "x": "b"}

	for column, refColumn := range want {
		got := findColumn(t, child, column)

		if !got.IsForeignKey {
			t.Errorf("child.%s should be a foreign key", column)
			continue
		}
		if got.References == nil {
			t.Errorf("child.%s has no reference target", column)
			continue
		}
		if got.References.Table != "parent" || got.References.Schema != fixtureSchema {
			t.Errorf("child.%s references %s.%s, want %s.parent",
				column, got.References.Schema, got.References.Table, fixtureSchema)
		}
		if got.References.Column != refColumn {
			t.Errorf("child.%s references parent.%s, want parent.%s",
				column, got.References.Column, refColumn)
		}
	}
}

func TestIntrospectComments(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")

	if child.Comment != "a child table" {
		t.Errorf("want the table comment, got %q", child.Comment)
	}
	if got := findColumn(t, child, "label").Comment; got != "a label" {
		t.Errorf("want the column comment, got %q", got)
	}
}

func TestIntrospectViewKind(t *testing.T) {
	db := introspectFixture(t)

	if got := findTable(t, db, "child_view").Kind; got != "view" {
		t.Errorf("want kind view, got %q", got)
	}
	if got := findTable(t, db, "child").Kind; got != "table" {
		t.Errorf("want kind table, got %q", got)
	}
}

func TestIntrospectRowEstimateForUnanalysedTable(t *testing.T) {
	db := introspectFixture(t)
	child := findTable(t, db, "child")

	if child.RowCount > 0 {
		t.Errorf("a freshly created table should report 0 or -1 rows, got %d", child.RowCount)
	}
}

func TestIntrospectOnClosedConnection(t *testing.T) {
	conn := testConn(t)
	_ = conn.Close()

	if _, err := conn.Introspect(context.Background()); driver.CodeOf(err) != driver.CodeNotConnected {
		t.Fatalf("want %s, got %v", driver.CodeNotConnected, err)
	}
}

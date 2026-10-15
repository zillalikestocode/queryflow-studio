package postgres

import (
	"context"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const editSchema = "qf_update_test"

func editFixture(t *testing.T) *Conn {
	t.Helper()

	conn := testConn(t)
	ctx := context.Background()

	for _, sql := range []string{
		"DROP SCHEMA IF EXISTS " + editSchema + " CASCADE",
		"CREATE SCHEMA " + editSchema,
		"CREATE TABLE " + editSchema + `.people (id int PRIMARY KEY, name text, score int)`,
		"INSERT INTO " + editSchema + `.people VALUES (1,'ada',10), (2,'grace',20), (3,'alan',30)`,
		"CREATE TABLE " + editSchema + `.pairs (a int, b int, note text, PRIMARY KEY (a, b))`,
		"INSERT INTO " + editSchema + `.pairs VALUES (1,2,'first'), (3,4,'second')`,
		"CREATE TABLE " + editSchema + `.keyless (x int, y text)`,
		"INSERT INTO " + editSchema + `.keyless VALUES (1,'one'), (1,'also one')`,
	} {
		if _, err := conn.pool.Exec(ctx, sql); err != nil {
			t.Fatalf("fixture %q: %v", sql, err)
		}
	}

	t.Cleanup(func() {
		_, _ = conn.pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+editSchema+" CASCADE")
	})

	return conn
}

func peopleRef() domain.TableRef { return domain.TableRef{Schema: editSchema, Name: "people"} }

func scoreOf(t *testing.T, conn *Conn, id int) (string, int) {
	t.Helper()

	var name string
	var score int
	err := conn.pool.QueryRow(context.Background(),
		"SELECT name, score FROM "+editSchema+".people WHERE id = $1", id).Scan(&name, &score)
	if err != nil {
		t.Fatalf("read back id %d: %v", id, err)
	}
	return name, score
}

// This is v1 finding A1. Its updateRow built `WHERE id = $<value>`, using the
// row's primary key *value* as a parameter index, and pushed no key value into
// the argument list. Editing id 3 produced `WHERE id = $3`, which bound the
// third updated column instead. Every assertion below fails against that code.
func TestUpdateRowTouchesOnlyTheAddressedRow(t *testing.T) {
	conn := editFixture(t)

	affected, err := conn.UpdateRow(context.Background(), peopleRef(),
		[]domain.ColumnValue{{Column: "id", Value: 3}},
		map[string]any{"name": "alan turing", "score": 99},
	)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if affected != 1 {
		t.Fatalf("want exactly 1 row affected, got %d", affected)
	}

	if name, score := scoreOf(t, conn, 3); name != "alan turing" || score != 99 {
		t.Fatalf("target row not updated: %q / %d", name, score)
	}
	for _, id := range []int{1, 2} {
		name, score := scoreOf(t, conn, id)
		if (id == 1 && (name != "ada" || score != 10)) || (id == 2 && (name != "grace" || score != 20)) {
			t.Fatalf("row %d was collateral damage: %q / %d", id, name, score)
		}
	}
}

func TestUpdateRowCompositeKey(t *testing.T) {
	conn := editFixture(t)

	affected, err := conn.UpdateRow(context.Background(),
		domain.TableRef{Schema: editSchema, Name: "pairs"},
		[]domain.ColumnValue{{Column: "a", Value: 3}, {Column: "b", Value: 4}},
		map[string]any{"note": "edited"},
	)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if affected != 1 {
		t.Fatalf("want 1 row, got %d", affected)
	}

	var note string
	if err := conn.pool.QueryRow(context.Background(),
		"SELECT note FROM "+editSchema+".pairs WHERE a = 1 AND b = 2").Scan(&note); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if note != "first" {
		t.Fatalf("the other row was modified: %q", note)
	}
}

func TestUpdateRowRequiresTheWholeCompositeKey(t *testing.T) {
	conn := editFixture(t)

	_, err := conn.UpdateRow(context.Background(),
		domain.TableRef{Schema: editSchema, Name: "pairs"},
		[]domain.ColumnValue{{Column: "a", Value: 3}},
		map[string]any{"note": "half a key"},
	)
	if got := driver.CodeOf(err); got != driver.CodeInvalidRequest {
		t.Fatalf("a partial key must be refused, got %s (%v)", got, err)
	}
}

func TestUpdateRowRefusesNonKeyColumns(t *testing.T) {
	conn := editFixture(t)

	// `name` is a real column but not the key. Allowing it would rewrite every
	// row sharing that name.
	_, err := conn.UpdateRow(context.Background(), peopleRef(),
		[]domain.ColumnValue{{Column: "name", Value: "ada"}},
		map[string]any{"score": 0},
	)
	if got := driver.CodeOf(err); got != driver.CodeInvalidRequest {
		t.Fatalf("want %s, got %s (%v)", driver.CodeInvalidRequest, got, err)
	}
}

func TestUpdateRowRefusesTableWithoutPrimaryKey(t *testing.T) {
	conn := editFixture(t)

	_, err := conn.UpdateRow(context.Background(),
		domain.TableRef{Schema: editSchema, Name: "keyless"},
		[]domain.ColumnValue{{Column: "x", Value: 1}},
		map[string]any{"y": "changed"},
	)
	if got := driver.CodeOf(err); got != driver.CodeNoPrimaryKey {
		t.Fatalf("want %s, got %s (%v)", driver.CodeNoPrimaryKey, got, err)
	}

	var count int
	if err := conn.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM "+editSchema+".keyless WHERE y = 'changed'").Scan(&count); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if count != 0 {
		t.Fatalf("nothing should have been written, got %d changed rows", count)
	}
}

func TestUpdateRowRejectsUnknownColumns(t *testing.T) {
	conn := editFixture(t)
	ctx := context.Background()

	_, err := conn.UpdateRow(ctx, peopleRef(),
		[]domain.ColumnValue{{Column: "id", Value: 1}},
		map[string]any{"nope": 1},
	)
	if got := driver.CodeOf(err); got != driver.CodeUnknownColumn {
		t.Errorf("unknown set column: want %s, got %s", driver.CodeUnknownColumn, got)
	}

	_, err = conn.UpdateRow(ctx, peopleRef(),
		[]domain.ColumnValue{{Column: "nope", Value: 1}},
		map[string]any{"score": 1},
	)
	if got := driver.CodeOf(err); got != driver.CodeUnknownColumn {
		t.Errorf("unknown key column: want %s, got %s", driver.CodeUnknownColumn, got)
	}
}

func TestUpdateRowRejectsInjectionThroughColumnNames(t *testing.T) {
	conn := editFixture(t)
	ctx := context.Background()

	for _, attempt := range []string{
		`score" = 0, "name`,
		`score; DROP TABLE ` + editSchema + `.people; --`,
		`" , "name`,
	} {
		_, err := conn.UpdateRow(ctx, peopleRef(),
			[]domain.ColumnValue{{Column: "id", Value: 1}},
			map[string]any{attempt: 0},
		)
		if got := driver.CodeOf(err); got != driver.CodeUnknownColumn {
			t.Errorf("%q: want %s, got %s", attempt, driver.CodeUnknownColumn, got)
		}
	}

	if name, score := scoreOf(t, conn, 1); name != "ada" || score != 10 {
		t.Fatalf("row 1 was modified by an injection attempt: %q / %d", name, score)
	}
}

func TestUpdateRowReportsAMissingRow(t *testing.T) {
	conn := editFixture(t)

	_, err := conn.UpdateRow(context.Background(), peopleRef(),
		[]domain.ColumnValue{{Column: "id", Value: 999}},
		map[string]any{"score": 1},
	)
	if got := driver.CodeOf(err); got != driver.CodeNotFound {
		t.Fatalf("want %s, got %s (%v)", driver.CodeNotFound, got, err)
	}
}

func TestUpdateRowWritesNull(t *testing.T) {
	conn := editFixture(t)

	if _, err := conn.UpdateRow(context.Background(), peopleRef(),
		[]domain.ColumnValue{{Column: "id", Value: 1}},
		map[string]any{"name": nil},
	); err != nil {
		t.Fatalf("update: %v", err)
	}

	var name *string
	if err := conn.pool.QueryRow(context.Background(),
		"SELECT name FROM "+editSchema+".people WHERE id = 1").Scan(&name); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if name != nil {
		t.Fatalf("want NULL, got %q", *name)
	}
}

func TestUpdateRowRejectsEmptyChangeSet(t *testing.T) {
	conn := editFixture(t)

	_, err := conn.UpdateRow(context.Background(), peopleRef(),
		[]domain.ColumnValue{{Column: "id", Value: 1}},
		map[string]any{},
	)
	if got := driver.CodeOf(err); got != driver.CodeInvalidRequest {
		t.Fatalf("want %s, got %s (%v)", driver.CodeInvalidRequest, got, err)
	}
}

func TestUpdateRowSurfacesConstraintViolations(t *testing.T) {
	conn := editFixture(t)

	// id 2 already exists, so this is a real unique violation from the server.
	_, err := conn.UpdateRow(context.Background(), peopleRef(),
		[]domain.ColumnValue{{Column: "id", Value: 1}},
		map[string]any{"id": 2},
	)
	if got := driver.CodeOf(err); got != driver.CodeConstraintViolation {
		t.Fatalf("want %s, got %s (%v)", driver.CodeConstraintViolation, got, err)
	}
}

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func TestExecuteSingleValue(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{SQL: "SELECT 1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(got.Rows) != 1 || len(got.Rows[0]) != 1 {
		t.Fatalf("want one row of one column, got %v", got.Rows)
	}
	if got.RowsAffected != -1 {
		t.Errorf("SELECT should report -1 rows affected, got %d", got.RowsAffected)
	}
	if got.Truncated {
		t.Error("one row should not be truncated")
	}
}

func TestExecuteColumnMetadata(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL: "SELECT 1::int AS a, 'x'::text AS b",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	want := []domain.ResultColumn{
		{Name: "a", DataType: "int4"},
		{Name: "b", DataType: "text"},
	}
	if len(got.Columns) != len(want) {
		t.Fatalf("want %d columns, got %v", len(want), got.Columns)
	}
	for i, w := range want {
		if got.Columns[i] != w {
			t.Errorf("column %d: want %+v, got %+v", i, w, got.Columns[i])
		}
	}
}

func TestExecuteArgsAreBound(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL:  "SELECT $1::int + $2::int",
		Args: []any{2, 3},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Rows[0][0] != int32(5) {
		t.Fatalf("want 5, got %v (%T)", got.Rows[0][0], got.Rows[0][0])
	}
}

func TestExecuteTruncation(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	got, err := conn.Execute(ctx, driver.Statement{
		SQL:     "SELECT generate_series(1, 100)",
		MaxRows: 10,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(got.Rows) != 10 {
		t.Fatalf("want 10 rows, got %d", len(got.Rows))
	}
	if !got.Truncated {
		t.Error("want Truncated true")
	}
}

func TestExecuteTruncationBoundary(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	exact, err := conn.Execute(ctx, driver.Statement{
		SQL:     "SELECT generate_series(1, 100)",
		MaxRows: 100,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(exact.Rows) != 100 {
		t.Fatalf("want 100 rows, got %d", len(exact.Rows))
	}
	if exact.Truncated {
		t.Error("exactly MaxRows rows must not be reported as truncated")
	}

	overBy1, err := conn.Execute(ctx, driver.Statement{
		SQL:     "SELECT generate_series(1, 101)",
		MaxRows: 100,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !overBy1.Truncated {
		t.Error("one row over MaxRows must be reported as truncated")
	}
}

func TestExecuteRowsAffected(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	got, err := conn.Execute(ctx, driver.Statement{
		SQL: "CREATE TABLE queryflow_exec_rows (id int)",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = conn.Execute(context.Background(), driver.Statement{SQL: "DROP TABLE IF EXISTS queryflow_exec_rows"})
	})
	if got.RowsAffected != 0 {
		t.Errorf("CREATE TABLE should report 0 rows affected, got %d", got.RowsAffected)
	}

	inserted, err := conn.Execute(ctx, driver.Statement{
		SQL: "INSERT INTO queryflow_exec_rows VALUES (1), (2), (3)",
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if inserted.RowsAffected != 3 {
		t.Errorf("want 3 rows affected, got %d", inserted.RowsAffected)
	}
}

func TestExecuteReadOnlyRefusesWrites(t *testing.T) {
	conn := testConn(t)

	_, err := conn.Execute(context.Background(), driver.Statement{
		SQL:      "CREATE TABLE queryflow_readonly_exec (id int)",
		ReadOnly: true,
	})
	if got := driver.CodeOf(err); got != driver.CodeReadOnlyViolation {
		t.Fatalf("want %s, got %s (%v)", driver.CodeReadOnlyViolation, got, err)
	}
}

func TestExecuteReadOnlyAllowsReads(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL:      "SELECT 1",
		ReadOnly: true,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(got.Rows) != 1 {
		t.Fatalf("want one row, got %v", got.Rows)
	}
}

func TestExecuteNumericKeepsPrecision(t *testing.T) {
	conn := testConn(t)

	const want = "12345678901234567890.12345"

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL: "SELECT " + want + "::numeric",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	value := got.Rows[0][0]
	if value != want {
		t.Fatalf("numeric precision lost: want %q, got %v (%T)", want, value, value)
	}
}

func TestExecuteUUIDIsAString(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{SQL: "SELECT gen_random_uuid()"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	value, ok := got.Rows[0][0].(string)
	if !ok {
		t.Fatalf("want a string, got %v (%T)", got.Rows[0][0], got.Rows[0][0])
	}
	if len(value) != 36 {
		t.Fatalf("want a 36-character uuid, got %q", value)
	}
}

func TestExecuteNullIsNil(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{SQL: "SELECT NULL::text"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Rows[0][0] != nil {
		t.Fatalf("want nil, got %v (%T)", got.Rows[0][0], got.Rows[0][0])
	}
}

func TestExecuteJSONBRoundTrips(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL: `SELECT '{"a":1}'::jsonb`,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	value := got.Rows[0][0]
	if _, isBytes := value.([]byte); isBytes {
		t.Fatalf("jsonb decoded as []byte, which would serialise as base64: %v", value)
	}
	t.Logf("jsonb decoded as %T: %v", value, value)
}

func TestExecuteCancellation(t *testing.T) {
	conn := testConn(t)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	defer cancel()

	_, err := conn.Execute(ctx, driver.Statement{SQL: "SELECT pg_sleep(5)"})
	if got := driver.CodeOf(err); got != driver.CodeCanceled {
		t.Fatalf("want %s, got %s (%v)", driver.CodeCanceled, got, err)
	}
}

func TestExecuteRejectsEmptyAndClosed(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	if _, err := conn.Execute(ctx, driver.Statement{SQL: "   "}); driver.CodeOf(err) != driver.CodeQueryFailed {
		t.Errorf("empty statement: want %s, got %v", driver.CodeQueryFailed, err)
	}

	_ = conn.Close()
	if _, err := conn.Execute(ctx, driver.Statement{SQL: "SELECT 1"}); driver.CodeOf(err) != driver.CodeNotConnected {
		t.Errorf("closed connection: want %s, got %v", driver.CodeNotConnected, err)
	}
}

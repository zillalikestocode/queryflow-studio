package postgres

import (
	"context"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func TestScriptRunsEveryStatement(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	t.Cleanup(func() {
		_, _ = conn.Execute(context.Background(), driver.Statement{
			SQL: "DROP SCHEMA IF EXISTS qf_script_test CASCADE",
		})
	})

	got, err := conn.Execute(ctx, driver.Statement{SQL: `
		DROP SCHEMA IF EXISTS qf_script_test CASCADE;
		CREATE SCHEMA qf_script_test;
		CREATE TABLE qf_script_test.t (id int PRIMARY KEY, label text);
		INSERT INTO qf_script_test.t VALUES (1, 'one'), (2, 'two'), (3, 'three');
	`})
	if err != nil {
		t.Fatalf("script: %v", err)
	}

	if got.Statements != 4 {
		t.Errorf("want 4 statements, got %d", got.Statements)
	}

	check, err := conn.Execute(ctx, driver.Statement{SQL: "SELECT count(*) FROM qf_script_test.t"})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if check.Rows[0][0] != int64(3) {
		t.Fatalf("want 3 rows inserted, got %v", check.Rows[0][0])
	}
}

func TestScriptReturnsLastResultSet(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL: "SELECT 1 AS first; SELECT 'second'::text AS second;",
	})
	if err != nil {
		t.Fatalf("script: %v", err)
	}

	if got.Statements != 2 {
		t.Errorf("want 2 statements, got %d", got.Statements)
	}
	if len(got.Columns) != 1 || got.Columns[0].Name != "second" {
		t.Fatalf("want the last result set, got columns %v", got.Columns)
	}
	if got.Rows[0][0] != "second" {
		t.Fatalf("want the last row, got %v", got.Rows[0][0])
	}
}

func TestScriptTypesSurviveTextProtocol(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL: `SELECT 7::int AS i, true AS b, 12345678901234567890.12345::numeric AS n,
		             gen_random_uuid() AS u, '{"a":1}'::jsonb AS j, NULL::text AS nul`,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	row := got.Rows[0]

	if row[0] != int32(7) {
		t.Errorf("int should decode to int32, got %v (%T)", row[0], row[0])
	}
	if row[1] != true {
		t.Errorf("bool should decode to bool, got %v (%T)", row[1], row[1])
	}
	if row[2] != "12345678901234567890.12345" {
		t.Errorf("numeric precision lost: got %v (%T)", row[2], row[2])
	}
	if s, ok := row[3].(string); !ok || len(s) != 36 {
		t.Errorf("uuid should be a 36-char string, got %v (%T)", row[3], row[3])
	}
	if _, isBytes := row[4].([]byte); isBytes {
		t.Errorf("jsonb decoded as []byte, which serialises as base64: %v", row[4])
	}
	if row[5] != nil {
		t.Errorf("NULL should decode to nil, got %v (%T)", row[5], row[5])
	}
}

func TestScriptStopsAtTheFailingStatement(t *testing.T) {
	conn := testConn(t)

	_, err := conn.Execute(context.Background(), driver.Statement{
		SQL: "SELECT 1; SELECT * FROM definitely_not_a_table; SELECT 2;",
	})
	if got := driver.CodeOf(err); got != driver.CodeUnknownTable {
		t.Fatalf("want %s, got %s (%v)", driver.CodeUnknownTable, got, err)
	}
}

func TestScriptReadOnlyStillRefusesWrites(t *testing.T) {
	conn := testConn(t)

	_, err := conn.Execute(context.Background(), driver.Statement{
		SQL:      "SELECT 1; CREATE TABLE qf_script_readonly (id int);",
		ReadOnly: true,
	})
	if got := driver.CodeOf(err); got != driver.CodeReadOnlyViolation {
		t.Fatalf("want %s, got %s (%v)", driver.CodeReadOnlyViolation, got, err)
	}
}

func TestScriptTruncationStillApplies(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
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

func TestParameterisedQueryStillUsesExtendedProtocol(t *testing.T) {
	conn := testConn(t)

	got, err := conn.Execute(context.Background(), driver.Statement{
		SQL:  "SELECT $1::int + $2::int AS total",
		Args: []any{2, 3},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Rows[0][0] != int32(5) {
		t.Fatalf("want 5, got %v (%T)", got.Rows[0][0], got.Rows[0][0])
	}
	if got.Statements != 0 {
		t.Errorf("the extended-protocol path reports no statement count, got %d", got.Statements)
	}
}

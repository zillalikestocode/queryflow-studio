package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func testConn(t *testing.T) *Conn {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run tests that need a database")
	}

	conn, err := New().Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return conn.(*Conn)
}

func TestMapErrorNilIsNil(t *testing.T) {
	if got := mapError(nil); got != nil {
		t.Fatalf("want nil, got %v", got)
	}
}

func TestMapErrorUnknownFallsBackToQueryFailed(t *testing.T) {
	got := driver.CodeOf(mapError(errors.New("something we do not recognise")))
	if got != driver.CodeQueryFailed {
		t.Fatalf("want %s, got %s", driver.CodeQueryFailed, got)
	}
}

func TestCodeForSQLStateClassFallback(t *testing.T) {
	cases := map[string]string{
		"08999": driver.CodeNotConnected,
		"23999": driver.CodeConstraintViolation,
		"28999": driver.CodeConnectFailed,
		"99999": driver.CodeQueryFailed,
	}
	for state, want := range cases {
		if got := codeForSQLState(state); got != want {
			t.Errorf("sqlstate %s: want %s, got %s", state, want, got)
		}
	}
}

func TestMapErrorAgainstRealPostgres(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	cases := []struct {
		name string
		sql  string
		want string
	}{
		{"undefined table", "SELECT * FROM definitely_not_a_table", driver.CodeUnknownTable},
		{"undefined column", "SELECT definitely_not_a_column FROM pg_class", driver.CodeUnknownColumn},
		{"syntax error", "SELECT FROM WHERE", driver.CodeQueryFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := conn.pool.Exec(ctx, tc.sql)
			if got := driver.CodeOf(mapError(err)); got != tc.want {
				t.Fatalf("want %s, got %s (%v)", tc.want, got, err)
			}
		})
	}
}

func TestMapErrorReadOnlyViolation(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	tx, err := conn.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin read-only tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, "CREATE TEMP TABLE queryflow_readonly_probe (id int)")
	if got := driver.CodeOf(mapError(err)); got != driver.CodeReadOnlyViolation {
		t.Fatalf("want %s, got %s (%v)", driver.CodeReadOnlyViolation, got, err)
	}
}

func TestMapErrorStatementTimeout(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	pooled, err := conn.pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer pooled.Release()

	if _, err := pooled.Exec(ctx, "SET statement_timeout = 50"); err != nil {
		t.Fatalf("set statement_timeout: %v", err)
	}

	_, err = pooled.Exec(ctx, "SELECT pg_sleep(1)")
	if got := driver.CodeOf(mapError(err)); got != driver.CodeTimeout {
		t.Fatalf("want %s, got %s (%v)", driver.CodeTimeout, got, err)
	}
}

func TestMapErrorContextDeadlineBeatsSQLState(t *testing.T) {
	conn := testConn(t)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := conn.pool.Exec(ctx, "SELECT pg_sleep(5)")
	if got := driver.CodeOf(mapError(err)); got != driver.CodeTimeout {
		t.Fatalf("want %s, got %s (%v)", driver.CodeTimeout, got, err)
	}
}

func TestMapErrorContextCancelBeatsSQLState(t *testing.T) {
	conn := testConn(t)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	defer cancel()

	_, err := conn.pool.Exec(ctx, "SELECT pg_sleep(5)")
	if got := driver.CodeOf(mapError(err)); got != driver.CodeCanceled {
		t.Fatalf("want %s, got %s (%v)", driver.CodeCanceled, got, err)
	}
}

func TestMapErrorConstraintViolationCarriesDetails(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	pooled, err := conn.pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer pooled.Release()

	if _, err := pooled.Exec(ctx, "CREATE TEMP TABLE queryflow_unique_probe (id int PRIMARY KEY)"); err != nil {
		t.Fatalf("create temp table: %v", err)
	}
	if _, err := pooled.Exec(ctx, "INSERT INTO queryflow_unique_probe VALUES (1)"); err != nil {
		t.Fatalf("first insert: %v", err)
	}

	_, err = pooled.Exec(ctx, "INSERT INTO queryflow_unique_probe VALUES (1)")
	mapped := mapError(err)

	if got := driver.CodeOf(mapped); got != driver.CodeConstraintViolation {
		t.Fatalf("want %s, got %s (%v)", driver.CodeConstraintViolation, got, err)
	}

	var de *driver.Error
	if !errors.As(mapped, &de) {
		t.Fatalf("mapped error is not a *driver.Error: %T", mapped)
	}
	if de.Details["constraint"] == nil {
		t.Errorf("expected a constraint name in Details, got %v", de.Details)
	}
	if de.Details["sqlstate"] != sqlstateUniqueViolation {
		t.Errorf("expected sqlstate %s, got %v", sqlstateUniqueViolation, de.Details["sqlstate"])
	}
}

func TestMapErrorSyntaxErrorCarriesPosition(t *testing.T) {
	conn := testConn(t)

	_, err := conn.pool.Exec(context.Background(), "SELECT * FRM pg_class")
	mapped := mapError(err)

	var de *driver.Error
	if !errors.As(mapped, &de) {
		t.Fatalf("mapped error is not a *driver.Error: %T", mapped)
	}
	if de.Details["position"] == nil {
		t.Errorf("expected a character position in Details, got %v", de.Details)
	}
}

package session

import (
	"context"
	"sync"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func openSession(t *testing.T) (*Manager, *Session) {
	t.Helper()

	m, dsn := newTestManager(t)
	opened, err := m.Open(context.Background(), OpenParams{DSN: dsn, Name: "pinned"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return m, opened
}

func TestTempTableSurvivesBetweenCalls(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	if _, err := s.Execute(ctx, driver.Statement{
		SQL: "CREATE TEMP TABLE qf_pin_probe (id int)",
	}); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	if _, err := s.Execute(ctx, driver.Statement{
		SQL: "INSERT INTO qf_pin_probe VALUES (1), (2)",
	}); err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := s.Execute(ctx, driver.Statement{SQL: "SELECT count(*) FROM qf_pin_probe"})
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if got.Rows[0][0] != int64(2) {
		t.Fatalf("want 2 rows in the temp table, got %v", got.Rows[0][0])
	}
}

func TestSessionSettingsPersist(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	if _, err := s.Execute(ctx, driver.Statement{SQL: "SET application_name = 'qf_pin_test'"}); err != nil {
		t.Fatalf("set: %v", err)
	}

	got, err := s.Execute(ctx, driver.Statement{SQL: "SHOW application_name"})
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if got.Rows[0][0] != "qf_pin_test" {
		t.Fatalf("want the setting to persist, got %v", got.Rows[0][0])
	}
}

func TestManualTransactionSpansCalls(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	steps := []string{
		"BEGIN",
		"CREATE TEMP TABLE qf_pin_tx (id int)",
		"INSERT INTO qf_pin_tx VALUES (1)",
		"ROLLBACK",
	}
	for _, sql := range steps {
		if _, err := s.Execute(ctx, driver.Statement{SQL: sql}); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	_, err := s.Execute(ctx, driver.Statement{SQL: "SELECT * FROM qf_pin_tx"})
	if got := driver.CodeOf(err); got != driver.CodeUnknownTable {
		t.Fatalf("rollback should have discarded the temp table, got %s (%v)", got, err)
	}
}

func TestIntrospectDoesNotUseThePin(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	if _, err := s.Execute(ctx, driver.Statement{
		SQL: "CREATE TEMP TABLE qf_pin_isolation (id int)",
	}); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	// Introspection runs on a pooled connection, so it must not observe the
	// pinned session's temp table. That separation is what keeps the schema
	// sidebar responsive while a long query holds the pin.
	db, err := s.Conn().Introspect(ctx)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}
	for _, table := range db.Tables {
		if table.Name == "qf_pin_isolation" {
			t.Fatal("introspection should not see the pinned session's temp table")
		}
	}
}

func TestPinIsReusedAcrossCalls(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	first, err := s.Execute(ctx, driver.Statement{SQL: "SELECT pg_backend_pid()"})
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := s.Execute(ctx, driver.Statement{SQL: "SELECT pg_backend_pid()"})
	if err != nil {
		t.Fatalf("second: %v", err)
	}

	if first.Rows[0][0] != second.Rows[0][0] {
		t.Fatalf("want the same backend across calls, got %v then %v", first.Rows[0][0], second.Rows[0][0])
	}
}

func TestSeparateSessionsGetSeparateBackends(t *testing.T) {
	m, first := openSession(t)
	ctx := context.Background()

	second, err := m.Open(ctx, OpenParams{DSN: first.dsn, Name: "other"})
	if err != nil {
		t.Fatalf("second open: %v", err)
	}

	a, err := first.Execute(ctx, driver.Statement{SQL: "SELECT pg_backend_pid()"})
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	b, err := second.Execute(ctx, driver.Statement{SQL: "SELECT pg_backend_pid()"})
	if err != nil {
		t.Fatalf("second: %v", err)
	}

	if a.Rows[0][0] == b.Rows[0][0] {
		t.Fatal("separate sessions must not share a backend")
	}
}

func TestConcurrentExecutesOnOneSessionSerialise(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	const callers = 12

	var wg sync.WaitGroup
	errs := make([]error, callers)

	for i := range callers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = s.Execute(ctx, driver.Statement{SQL: "SELECT 1"})
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d failed: %v", i, err)
		}
	}
}

func TestExecuteAfterCloseReportsNotConnected(t *testing.T) {
	m, s := openSession(t)
	ctx := context.Background()

	if _, err := s.Execute(ctx, driver.Statement{SQL: "SELECT 1"}); err != nil {
		t.Fatalf("warm up the pin: %v", err)
	}
	if err := m.Close(s.ID); err != nil {
		t.Fatalf("close: %v", err)
	}

	if _, err := s.Execute(ctx, driver.Statement{SQL: "SELECT 1"}); driver.CodeOf(err) != driver.CodeNotConnected {
		t.Fatalf("want %s, got %v", driver.CodeNotConnected, err)
	}
}

func TestTxStateTracksHandDrivenTransaction(t *testing.T) {
	_, s := openSession(t)
	ctx := context.Background()

	if got := s.TxState(); got != driver.TxNone {
		t.Fatalf("before BEGIN: got %q, want %q", got, driver.TxNone)
	}

	if _, err := s.Execute(ctx, driver.Statement{SQL: "BEGIN"}); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if got := s.TxState(); got != driver.TxOpen {
		t.Fatalf("after BEGIN: got %q, want %q", got, driver.TxOpen)
	}

	// A read-only statement inside the user's transaction must not wrap
	// itself in another one: its deferred rollback would discard their work.
	if _, err := s.Execute(ctx, driver.Statement{SQL: "SELECT 1", ReadOnly: true}); err != nil {
		t.Fatalf("read-only select in tx: %v", err)
	}
	if got := s.TxState(); got != driver.TxOpen {
		t.Fatalf("after read-only select: got %q, want %q", got, driver.TxOpen)
	}

	if _, err := s.Execute(ctx, driver.Statement{SQL: "SELECT no_such_column"}); err == nil {
		t.Fatal("expected the bad statement to fail")
	}
	if got := s.TxState(); got != driver.TxFailed {
		t.Fatalf("after failed statement: got %q, want %q", got, driver.TxFailed)
	}

	if _, err := s.Execute(ctx, driver.Statement{SQL: "ROLLBACK"}); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if got := s.TxState(); got != driver.TxNone {
		t.Fatalf("after ROLLBACK: got %q, want %q", got, driver.TxNone)
	}
}

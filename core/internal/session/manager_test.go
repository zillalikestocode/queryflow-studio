package session

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver/postgres"
)

func TestMain(m *testing.M) {
	driver.Register(postgres.New(), "postgres", "postgresql")
	os.Exit(m.Run())
}

func testDSN(t *testing.T) string {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run tests that need a database")
	}
	return dsn
}

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()

	dsn := testDSN(t)
	m := NewManager()
	t.Cleanup(func() { _ = m.CloseAll() })
	return m, dsn
}

func TestOpenThenGet(t *testing.T) {
	m, dsn := newTestManager(t)

	opened, err := m.Open(context.Background(), OpenParams{DSN: dsn, Name: "local"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if opened.ID == "" {
		t.Fatal("want a non-empty id")
	}
	if opened.DriverName != "postgresql" {
		t.Errorf("want driver postgresql, got %q", opened.DriverName)
	}
	if len(opened.Capabilities) == 0 {
		t.Error("want capabilities to be populated")
	}

	got, err := m.Get(opened.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != opened {
		t.Error("get should return the same session")
	}
	if got.Conn() == nil {
		t.Error("want a live connection")
	}
}

func TestGetUnknownID(t *testing.T) {
	m := NewManager()

	_, err := m.Get("nope")
	if got := driver.CodeOf(err); got != driver.CodeNotConnected {
		t.Fatalf("want %s, got %s (%v)", driver.CodeNotConnected, got, err)
	}
}

func TestCloseThenGet(t *testing.T) {
	m, dsn := newTestManager(t)

	opened, err := m.Open(context.Background(), OpenParams{DSN: dsn})
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	if err := m.Close(opened.ID); err != nil {
		t.Fatalf("close: %v", err)
	}

	if _, err := m.Get(opened.ID); driver.CodeOf(err) != driver.CodeNotConnected {
		t.Fatalf("want %s after close, got %v", driver.CodeNotConnected, err)
	}
}

func TestCloseTwiceReportsNotConnected(t *testing.T) {
	m, dsn := newTestManager(t)

	opened, err := m.Open(context.Background(), OpenParams{DSN: dsn})
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	if err := m.Close(opened.ID); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := m.Close(opened.ID); driver.CodeOf(err) != driver.CodeNotConnected {
		t.Fatalf("second close: want %s, got %v", driver.CodeNotConnected, err)
	}
}

func TestFailedOpenLeavesNoSession(t *testing.T) {
	m := NewManager()

	if _, err := m.Open(context.Background(), OpenParams{DSN: "not-a-dsn"}); err == nil {
		t.Fatal("want an error for a malformed dsn")
	}
	if _, err := m.Open(context.Background(), OpenParams{
		DSN: "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=2",
	}); err == nil {
		t.Fatal("want an error for an unreachable host")
	}

	if got := m.List(); len(got) != 0 {
		t.Fatalf("failed opens must leave no sessions, got %d", len(got))
	}
}

func TestOpenTwiceGivesDistinctSessions(t *testing.T) {
	m, dsn := newTestManager(t)
	ctx := context.Background()

	first, err := m.Open(ctx, OpenParams{DSN: dsn, Name: "one"})
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	second, err := m.Open(ctx, OpenParams{DSN: dsn, Name: "two"})
	if err != nil {
		t.Fatalf("second open: %v", err)
	}

	if first.ID == second.ID {
		t.Fatal("opening the same dsn twice must produce distinct ids")
	}
	if got := m.List(); len(got) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(got))
	}
}

func TestCloseAllEmptiesTheManager(t *testing.T) {
	m, dsn := newTestManager(t)
	ctx := context.Background()

	for range 3 {
		if _, err := m.Open(ctx, OpenParams{DSN: dsn}); err != nil {
			t.Fatalf("open: %v", err)
		}
	}

	if err := m.CloseAll(); err != nil {
		t.Fatalf("close all: %v", err)
	}
	if got := m.List(); len(got) != 0 {
		t.Fatalf("want no sessions after CloseAll, got %d", len(got))
	}
}

func TestListIsSortedByOpenedAt(t *testing.T) {
	m, dsn := newTestManager(t)
	ctx := context.Background()

	for _, name := range []string{"a", "b", "c"} {
		if _, err := m.Open(ctx, OpenParams{DSN: dsn, Name: name}); err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
	}

	got := m.List()
	for i := 1; i < len(got); i++ {
		if got[i].OpenedAt.Before(got[i-1].OpenedAt) {
			t.Fatalf("List is not ordered: %v before %v", got[i].OpenedAt, got[i-1].OpenedAt)
		}
	}
}

func TestSessionJSONHidesTheDSN(t *testing.T) {
	m, dsn := newTestManager(t)

	opened, err := m.Open(context.Background(), OpenParams{DSN: dsn, Name: "local"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	encoded, err := json.Marshal(opened)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	body := string(encoded)
	for _, secret := range []string{dsn, "postgres://", "sslmode"} {
		if strings.Contains(body, secret) {
			t.Fatalf("serialised session leaked %q: %s", secret, body)
		}
	}
	if !strings.Contains(body, `"driverName":"postgresql"`) {
		t.Errorf("expected driver name in the payload: %s", body)
	}
}

func TestConcurrentUse(t *testing.T) {
	m, dsn := newTestManager(t)
	ctx := context.Background()

	const goroutines = 50

	var wg sync.WaitGroup
	for i := range goroutines {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			switch i % 4 {
			case 0:
				opened, err := m.Open(ctx, OpenParams{DSN: dsn})
				if err == nil {
					_ = m.Close(opened.ID)
				}
			case 1:
				_, _ = m.Get("does-not-exist")
			case 2:
				_ = m.List()
			case 3:
				opened, err := m.Open(ctx, OpenParams{DSN: dsn})
				if err == nil {
					_, _ = m.Get(opened.ID)
				}
			}
		}(i)
	}
	wg.Wait()

	if err := m.CloseAll(); err != nil {
		t.Fatalf("close all: %v", err)
	}
	if got := m.List(); len(got) != 0 {
		t.Fatalf("want no sessions, got %d", len(got))
	}
}

func TestConcurrentDoubleClose(t *testing.T) {
	m, dsn := newTestManager(t)

	opened, err := m.Open(context.Background(), OpenParams{DSN: dsn})
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	const closers = 20

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
	)

	for range closers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.Close(opened.ID); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if successes != 1 {
		t.Fatalf("exactly one close must succeed, got %d", successes)
	}
}

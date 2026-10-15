package history

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()

	store, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestRecordThenList(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	if err := store.Record(ctx, Entry{
		Target: "localhost/app", SQL: "select 1", DurationMS: 12, RowCount: 1, RowsAffected: -1,
	}); err != nil {
		t.Fatalf("record: %v", err)
	}

	got, err := store.List(ctx, Query{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 entry, got %d", len(got))
	}
	if got[0].SQL != "select 1" || got[0].DurationMS != 12 || got[0].Target != "localhost/app" {
		t.Fatalf("round trip lost data: %+v", got[0])
	}
	if got[0].StartedAt.IsZero() {
		t.Error("a missing timestamp should be filled in at record time")
	}
}

func TestNewestFirst(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	base := time.Now().Add(-time.Hour)
	for i := range 5 {
		if err := store.Record(ctx, Entry{
			SQL:       fmt.Sprintf("select %d", i),
			StartedAt: base.Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
	}

	got, _ := store.List(ctx, Query{})
	if got[0].SQL != "select 4" || got[4].SQL != "select 0" {
		t.Fatalf("want newest first, got %s … %s", got[0].SQL, got[4].SQL)
	}
}

func TestRecordsFailures(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	if err := store.Record(ctx, Entry{
		SQL: "select * from nope", ErrorCode: "unknown_table", ErrorMessage: `relation "nope" does not exist`,
	}); err != nil {
		t.Fatalf("record: %v", err)
	}

	got, _ := store.List(ctx, Query{})
	if got[0].ErrorCode != "unknown_table" {
		t.Fatalf("a failed query must still be recorded: %+v", got[0])
	}
}

func TestEmptyStatementIsNotRecorded(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	for _, sql := range []string{"", "   ", "\n\t"} {
		if err := store.Record(ctx, Entry{SQL: sql}); err != nil {
			t.Fatalf("record %q: %v", sql, err)
		}
	}

	got, _ := store.List(ctx, Query{})
	if len(got) != 0 {
		t.Fatalf("blank statements should not be kept, got %d", len(got))
	}
}

func TestSearch(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	for _, sql := range []string{
		"select * from customers",
		"select * from orders",
		"update customers set name = 'x'",
	} {
		_ = store.Record(ctx, Entry{SQL: sql})
	}

	got, err := store.List(ctx, Query{Search: "customers"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 matches, got %d", len(got))
	}
}

func TestSearchTreatsWildcardsLiterally(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	_ = store.Record(ctx, Entry{SQL: "select 100% as pct"})
	_ = store.Record(ctx, Entry{SQL: "select 1"})
	_ = store.Record(ctx, Entry{SQL: "select a_b"})

	// Unescaped, "%" would match every row and "_" any single character.
	if got, _ := store.List(ctx, Query{Search: "%"}); len(got) != 1 {
		t.Errorf(`searching "%%" should match one row, got %d`, len(got))
	}
	if got, _ := store.List(ctx, Query{Search: "a_b"}); len(got) != 1 {
		t.Errorf(`searching "a_b" should match one row, got %d`, len(got))
	}
}

func TestPaging(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	base := time.Now().Add(-time.Hour)
	for i := range 10 {
		_ = store.Record(ctx, Entry{SQL: fmt.Sprintf("q%d", i), StartedAt: base.Add(time.Duration(i) * time.Second)})
	}

	first, _ := store.List(ctx, Query{Limit: 4})
	second, _ := store.List(ctx, Query{Limit: 4, Offset: 4})

	if len(first) != 4 || len(second) != 4 {
		t.Fatalf("want 4 and 4, got %d and %d", len(first), len(second))
	}

	seen := map[string]bool{}
	for _, e := range append(first, second...) {
		if seen[e.SQL] {
			t.Fatalf("%s appeared on both pages", e.SQL)
		}
		seen[e.SQL] = true
	}
}

func TestDeleteAndClear(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	_ = store.Record(ctx, Entry{SQL: "keep me"})
	_ = store.Record(ctx, Entry{SQL: "delete me"})

	all, _ := store.List(ctx, Query{})
	if err := store.Delete(ctx, all[0].ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got, _ := store.List(ctx, Query{}); len(got) != 1 {
		t.Fatalf("want 1 remaining, got %d", len(got))
	}

	if err := store.Clear(ctx); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if got, _ := store.List(ctx, Query{}); len(got) != 0 {
		t.Fatalf("want none after clear, got %d", len(got))
	}
}

func TestPrunesToTheCap(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	for i := range keepEntries + 40 {
		if err := store.Record(ctx, Entry{SQL: fmt.Sprintf("q%d", i)}); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
	}

	var count int
	if err := store.db.QueryRowContext(ctx, "SELECT count(*) FROM queries").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count > keepEntries+1 {
		t.Fatalf("history should stay near %d entries, got %d", keepEntries, count)
	}

	got, _ := store.List(ctx, Query{Limit: 1})
	if got[0].SQL != fmt.Sprintf("q%d", keepEntries+39) {
		t.Fatalf("pruning removed the newest entry: %s", got[0].SQL)
	}
}

func TestSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	ctx := context.Background()

	first, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = first.Record(ctx, Entry{SQL: "select 1"})
	_ = first.Close()

	second, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer second.Close()

	got, _ := second.List(ctx, Query{})
	if len(got) != 1 || got[0].SQL != "select 1" {
		t.Fatalf("history should survive a restart, got %+v", got)
	}
}

func TestFileIsNotWorldReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")

	store, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("query text can contain real data; want 0600, got %o", perm)
	}
}

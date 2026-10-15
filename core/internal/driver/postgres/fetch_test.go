package postgres

import (
	"context"
	"fmt"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const pagedSchema = "qf_fetch_test"

func pagedFixture(t *testing.T) *Conn {
	t.Helper()

	conn := testConn(t)
	ctx := context.Background()

	statements := []string{
		"DROP SCHEMA IF EXISTS " + pagedSchema + " CASCADE",
		"CREATE SCHEMA " + pagedSchema,
		"CREATE TABLE " + pagedSchema + `.items (id int PRIMARY KEY, label text, score numeric(6,2))`,
		"INSERT INTO " + pagedSchema + `.items
		 SELECT g, 'row-' || lpad(g::text, 4, '0'), (g * 1.5)::numeric(6,2)
		 FROM generate_series(1, 250) g`,
		"CREATE TABLE " + pagedSchema + `.no_key (a int, b text)`,
		"INSERT INTO " + pagedSchema + `.no_key VALUES (1, 'x'), (2, 'y')`,
		`CREATE VIEW ` + pagedSchema + `.items_view AS SELECT id, label FROM ` + pagedSchema + `.items`,
	}
	for _, sql := range statements {
		if _, err := conn.pool.Exec(ctx, sql); err != nil {
			t.Fatalf("fixture %q: %v", sql, err)
		}
	}

	t.Cleanup(func() {
		_, _ = conn.pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+pagedSchema+" CASCADE")
	})

	return conn
}

func items() domain.TableRef {
	return domain.TableRef{Schema: pagedSchema, Name: "items"}
}

func TestFetchRowsFirstPage(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{Limit: 100, Offset: 0})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	if len(got.Rows) != 100 {
		t.Fatalf("want 100 rows, got %d", len(got.Rows))
	}
	if !got.Truncated {
		t.Error("Truncated should signal that another page exists")
	}
	if got.Rows[0][0] != int32(1) {
		t.Errorf("want the first row to be id 1, got %v", got.Rows[0][0])
	}
}

func TestFetchRowsPagesDoNotOverlap(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	seen := map[int32]bool{}

	for offset := 0; offset < 250; offset += 100 {
		got, err := conn.FetchRows(ctx, items(), domain.Page{Limit: 100, Offset: offset})
		if err != nil {
			t.Fatalf("offset %d: %v", offset, err)
		}
		for _, row := range got.Rows {
			id := row[0].(int32)
			if seen[id] {
				t.Fatalf("id %d appeared on more than one page", id)
			}
			seen[id] = true
		}
	}

	if len(seen) != 250 {
		t.Fatalf("want every row exactly once across pages, got %d of 250", len(seen))
	}
}

func TestFetchRowsLastPageIsNotTruncated(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{Limit: 100, Offset: 200})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	if len(got.Rows) != 50 {
		t.Fatalf("want the remaining 50 rows, got %d", len(got.Rows))
	}
	if got.Truncated {
		t.Error("the last page must not claim there is another")
	}
}

func TestFetchRowsDefaultsToPrimaryKeyOrder(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{Limit: 10})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	for i, row := range got.Rows {
		if row[0] != int32(i+1) {
			t.Fatalf("row %d: want id %d, got %v — default ordering is not by primary key", i, i+1, row[0])
		}
	}
}

func TestFetchRowsSort(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Limit: 5, SortBy: "label", Desc: true,
	})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	if got.Rows[0][1] != "row-0250" {
		t.Fatalf("want the highest label first, got %v", got.Rows[0][1])
	}
}

func TestFetchRowsRejectsUnknownSortColumn(t *testing.T) {
	conn := pagedFixture(t)

	_, err := conn.FetchRows(context.Background(), items(), domain.Page{SortBy: "nope"})
	if got := driver.CodeOf(err); got != driver.CodeUnknownColumn {
		t.Fatalf("want %s, got %s (%v)", driver.CodeUnknownColumn, got, err)
	}
}

func TestFetchRowsRejectsInjectionThroughSort(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	// Every one of these is checked against the catalog before it can reach the
	// query, so they fail as unknown columns rather than being quoted and run.
	for _, attempt := range []string{
		`id; DROP TABLE ` + pagedSchema + `.items`,
		`id" , (SELECT 1) AS "`,
		`"; --`,
	} {
		_, err := conn.FetchRows(ctx, items(), domain.Page{SortBy: attempt})
		if got := driver.CodeOf(err); got != driver.CodeUnknownColumn {
			t.Errorf("%q: want %s, got %s", attempt, driver.CodeUnknownColumn, got)
		}
	}

	still, err := conn.FetchRows(ctx, items(), domain.Page{Limit: 1})
	if err != nil || len(still.Rows) != 1 {
		t.Fatalf("the table should be untouched: %v", err)
	}
}

func TestFetchRowsRejectsUnknownTable(t *testing.T) {
	conn := pagedFixture(t)

	_, err := conn.FetchRows(context.Background(), domain.TableRef{
		Schema: pagedSchema, Name: "not_here",
	}, domain.Page{})
	if got := driver.CodeOf(err); got != driver.CodeUnknownTable {
		t.Fatalf("want %s, got %s (%v)", driver.CodeUnknownTable, got, err)
	}
}

func TestFetchRowsWorksWithoutAPrimaryKey(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), domain.TableRef{
		Schema: pagedSchema, Name: "no_key",
	}, domain.Page{Limit: 10})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(got.Rows))
	}
}

func TestFetchRowsWorksOnAView(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), domain.TableRef{
		Schema: pagedSchema, Name: "items_view",
	}, domain.Page{Limit: 3})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) != 3 || len(got.Columns) != 2 {
		t.Fatalf("want 3 rows of 2 columns, got %d x %d", len(got.Rows), len(got.Columns))
	}
}

func TestFetchRowsCapsPageSize(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{Limit: 999_999})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) > maxPageSize {
		t.Fatalf("page size should be capped at %d, got %d", maxPageSize, len(got.Rows))
	}
}

func TestFetchRowsHandlesQuotedIdentifiers(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	weird := `qf "odd" schema`
	table := `tbl "with" quotes`

	create := []string{
		fmt.Sprintf(`DROP SCHEMA IF EXISTS %s CASCADE`, quoteFor(weird)),
		fmt.Sprintf(`CREATE SCHEMA %s`, quoteFor(weird)),
		fmt.Sprintf(`CREATE TABLE %s.%s (id int PRIMARY KEY)`, quoteFor(weird), quoteFor(table)),
		fmt.Sprintf(`INSERT INTO %s.%s VALUES (1), (2)`, quoteFor(weird), quoteFor(table)),
	}
	for _, sql := range create {
		if _, err := conn.pool.Exec(ctx, sql); err != nil {
			t.Fatalf("fixture %q: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		_, _ = conn.pool.Exec(context.Background(), fmt.Sprintf(`DROP SCHEMA IF EXISTS %s CASCADE`, quoteFor(weird)))
	})

	got, err := conn.FetchRows(ctx, domain.TableRef{Schema: weird, Name: table}, domain.Page{Limit: 10})
	if err != nil {
		t.Fatalf("identifiers containing quotes must round-trip: %v", err)
	}
	if len(got.Rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(got.Rows))
	}
}

func quoteFor(s string) string {
	quoted, err := quoteIdent(s)
	if err != nil {
		panic(err)
	}
	return quoted
}

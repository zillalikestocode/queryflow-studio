package postgres

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func exportToFile(t *testing.T, conn *Conn, stmt driver.Statement) [][]string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "out.csv")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if _, err := conn.ExportCSV(context.Background(), stmt, file); err != nil {
		_ = file.Close()
		t.Fatalf("export: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	records, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
	if err != nil {
		t.Fatalf("the output must be valid CSV: %v", err)
	}
	return records
}

func TestExportWritesHeaderAndRows(t *testing.T) {
	conn := pagedFixture(t)

	records := exportToFile(t, conn, driver.Statement{
		SQL: "SELECT id, label FROM " + pagedSchema + ".items ORDER BY id LIMIT 3",
	})

	if len(records) != 4 {
		t.Fatalf("want a header plus 3 rows, got %d records", len(records))
	}
	if records[0][0] != "id" || records[0][1] != "label" {
		t.Fatalf("want column names in the header, got %v", records[0])
	}
	if records[1][0] != "1" || records[1][1] != "row-0001" {
		t.Fatalf("first row wrong: %v", records[1])
	}
}

func TestExportIsNotCappedByPageSize(t *testing.T) {
	conn := pagedFixture(t)

	// The fixture holds 250 rows and a page is 100. An export that quietly
	// stopped at a page boundary would be the obvious bug here.
	records := exportToFile(t, conn, driver.Statement{
		SQL: "SELECT id FROM " + pagedSchema + ".items",
	})

	if len(records) != 251 {
		t.Fatalf("want a header plus all 250 rows, got %d records", len(records))
	}
}

func TestExportEscapesAwkwardValues(t *testing.T) {
	conn := testConn(t)

	records := exportToFile(t, conn, driver.Statement{
		SQL: `SELECT 'has,comma'::text AS a, 'has"quote'::text AS b, e'has\nnewline'::text AS c`,
	})

	if len(records) != 2 {
		t.Fatalf("want a header plus one row, got %d", len(records))
	}
	want := []string{"has,comma", `has"quote`, "has\nnewline"}
	for i, expected := range want {
		if records[1][i] != expected {
			t.Errorf("field %d: want %q, got %q", i, expected, records[1][i])
		}
	}
}

func TestExportRendersNullAsAnEmptyField(t *testing.T) {
	conn := testConn(t)

	records := exportToFile(t, conn, driver.Statement{
		SQL: "SELECT NULL::text AS a, ''::text AS b",
	})

	// CSV cannot distinguish these two, and nothing is invented to pretend
	// otherwise. Asserted so the behaviour is deliberate rather than assumed.
	if records[1][0] != "" || records[1][1] != "" {
		t.Fatalf("want both empty, got %q and %q", records[1][0], records[1][1])
	}
}

func TestExportKeepsNumericPrecision(t *testing.T) {
	conn := testConn(t)

	records := exportToFile(t, conn, driver.Statement{
		SQL: "SELECT 12345678901234567890.12345::numeric AS n",
	})

	if records[1][0] != "12345678901234567890.12345" {
		t.Fatalf("numeric precision lost in export: %q", records[1][0])
	}
}

func TestExportReportsTheRowCount(t *testing.T) {
	conn := pagedFixture(t)

	var sink strings.Builder
	got, err := conn.ExportCSV(context.Background(), driver.Statement{
		SQL: "SELECT id FROM " + pagedSchema + ".items",
	}, &sink)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if got != 250 {
		t.Fatalf("want 250 rows reported, got %d", got)
	}
}

func TestExportSurfacesQueryErrors(t *testing.T) {
	conn := testConn(t)

	var sink strings.Builder
	_, err := conn.ExportCSV(context.Background(), driver.Statement{SQL: "SELECT * FROM nope"}, &sink)
	if got := driver.CodeOf(err); got != driver.CodeUnknownTable {
		t.Fatalf("want %s, got %s (%v)", driver.CodeUnknownTable, got, err)
	}
}

func TestPageStatementCarriesFiltersAndOrder(t *testing.T) {
	conn := pagedFixture(t)

	stmt, err := conn.PageStatement(context.Background(), items(), domain.Page{
		SortBy: "label",
		Desc:   true,
		Filter: []domain.Filter{{Column: "id", Op: "lte", Value: 5}},
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if !strings.Contains(stmt.SQL, "WHERE") || !strings.Contains(stmt.SQL, "ORDER BY") {
		t.Fatalf("want filter and order in the statement: %s", stmt.SQL)
	}
	if strings.Contains(stmt.SQL, "LIMIT") {
		t.Fatalf("an export must not be limited: %s", stmt.SQL)
	}

	records := exportToFile(t, conn, stmt)
	if len(records) != 6 {
		t.Fatalf("want a header plus the 5 matching rows, got %d", len(records))
	}
}

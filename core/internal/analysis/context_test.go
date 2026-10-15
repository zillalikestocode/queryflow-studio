package analysis

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func fixture(tables int, columns int) *domain.Database {
	db := &domain.Database{Name: "commerce"}

	for i := range tables {
		t := domain.Table{
			Schema:   "public",
			Name:     fmt.Sprintf("table_%02d", i),
			Kind:     "table",
			RowCount: int64(i * 100),
		}
		for c := range columns {
			t.Columns = append(t.Columns, domain.Column{
				Name:         fmt.Sprintf("col_%02d", c),
				DataType:     "text",
				Position:     c + 1,
				IsPrimaryKey: c == 0,
			})
		}
		db.Tables = append(db.Tables, t)
	}
	return db
}

// The whole justification for sending a schema outline is that it describes
// what can be asked and nothing about what anyone's rows hold.
func TestOutlineCarriesNoRowData(t *testing.T) {
	db := fixture(3, 4)
	db.Tables[0].Columns[1].Comment = "the customer's email"

	outline, _, err := Outline(db, nil)
	if err != nil {
		t.Fatalf("outline: %v", err)
	}

	text := string(outline)
	for _, leak := range []string{"ada@example", "4111 1111", "secret-value"} {
		if strings.Contains(text, leak) {
			t.Errorf("outline contains %q", leak)
		}
	}
	if !strings.Contains(text, "table_00") || !strings.Contains(text, "col_01") {
		t.Error("the outline is missing names it should carry")
	}
}

func TestOutlineDisclosesWhatItIncluded(t *testing.T) {
	db := fixture(3, 4)

	_, d, err := Outline(db, nil)
	if err != nil {
		t.Fatalf("outline: %v", err)
	}

	if d.TableCount != 3 {
		t.Errorf("tableCount = %d, want 3", d.TableCount)
	}
	if d.ColumnCount != 12 {
		t.Errorf("columnCount = %d, want 12", d.ColumnCount)
	}
	if d.SampleRows != 0 || d.IncludesData {
		t.Error("a schema outline reported that it includes data")
	}
	if d.Bytes == 0 {
		t.Error("no byte count was disclosed")
	}
	if len(d.Tables) != 3 {
		t.Errorf("named %d tables, want 3", len(d.Tables))
	}
	// Sorted, so the UI can show a stable list rather than one that reorders
	// between runs.
	for i := 1; i < len(d.Tables); i++ {
		if d.Tables[i-1] > d.Tables[i] {
			t.Fatalf("table names are not sorted: %v", d.Tables)
		}
	}
}

func TestFocusNarrowsToOneTable(t *testing.T) {
	db := fixture(20, 4)

	_, d, err := Outline(db, []domain.TableRef{{Schema: "public", Name: "table_07"}})
	if err != nil {
		t.Fatalf("outline: %v", err)
	}

	if d.TableCount != 1 || d.Tables[0] != "public.table_07" {
		t.Fatalf("focus did not narrow: %+v", d.Tables)
	}
}

// The cap keeps the largest tables, because a question is more likely to be
// about those than about whichever happened to sort first.
func TestTableCapKeepsTheLargest(t *testing.T) {
	db := fixture(MaxTables+40, 2)

	_, d, err := Outline(db, nil)
	if err != nil {
		t.Fatalf("outline: %v", err)
	}

	if len(d.Tables) != MaxTables {
		t.Fatalf("included %d tables, want %d", len(d.Tables), MaxTables)
	}
	if !d.Truncated || d.Note == "" {
		t.Error("truncation was not disclosed")
	}
	// table_00 has the fewest rows, so it is the one that should have gone.
	for _, name := range d.Tables {
		if name == "public.table_00" {
			t.Error("the smallest table was kept over larger ones")
		}
	}
}

func TestColumnCapIsDisclosed(t *testing.T) {
	db := fixture(1, MaxColumns+10)

	outline, d, err := Outline(db, nil)
	if err != nil {
		t.Fatalf("outline: %v", err)
	}
	if !d.Truncated {
		t.Error("column truncation was not disclosed")
	}
	if !strings.Contains(string(outline), "elidedColumns") {
		t.Error("the outline does not say columns were elided")
	}
}

// Failing loudly beats silently sending a fraction of the schema and letting
// the model answer from an incomplete picture.
func TestOversizedSchemaIsRefused(t *testing.T) {
	db := fixture(MaxTables, MaxColumns)
	for i := range db.Tables {
		for c := range db.Tables[i].Columns {
			db.Tables[i].Columns[c].Comment = strings.Repeat("x", 400)
		}
	}

	_, _, err := Outline(db, nil)
	if err == nil {
		t.Fatal("an oversized schema was accepted")
	}
	if driver.CodeOf(err) != driver.CodeInvalidRequest {
		t.Errorf("code = %s", driver.CodeOf(err))
	}
	if !strings.Contains(err.Error(), "Open a table") {
		t.Errorf("the error does not say what to do: %v", err)
	}
}

func TestNilSchemaIsRefused(t *testing.T) {
	if _, _, err := Outline(nil, nil); err == nil {
		t.Fatal("a nil schema was accepted")
	}
}

func TestDetailRejectsAnUnknownTable(t *testing.T) {
	db := fixture(3, 2)

	_, _, err := Detail(db, domain.TableRef{Schema: "public", Name: "nope"})
	if driver.CodeOf(err) != driver.CodeUnknownTable {
		t.Fatalf("want %s, got %v", driver.CodeUnknownTable, err)
	}
}

func TestSampleIsBounded(t *testing.T) {
	result := &domain.ResultSet{
		Columns: []domain.ResultColumn{{Name: "id"}, {Name: "email"}},
	}
	for i := range 50 {
		result.Rows = append(result.Rows, []any{i, fmt.Sprintf("user%d@example.test", i)})
	}

	encoded, n, err := Sample(result, 100)
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	if n != MaxSample {
		t.Fatalf("returned %d rows, want the cap of %d", n, MaxSample)
	}

	var rows []map[string]any
	if err := json.Unmarshal(encoded, &rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(rows) != MaxSample {
		t.Fatalf("encoded %d rows", len(rows))
	}
	if rows[0]["email"] != "user0@example.test" {
		t.Errorf("values did not survive: %v", rows[0])
	}
}

func TestEmptySampleIsNothing(t *testing.T) {
	encoded, n, err := Sample(&domain.ResultSet{}, 5)
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	if n != 0 || encoded != nil {
		t.Errorf("an empty result produced %d rows", n)
	}
	if _, n, _ := Sample(nil, 5); n != 0 {
		t.Error("a nil result produced rows")
	}
}

// One cell can hold a whole document, and without a cap a single blob becomes
// most of what gets sent.
func TestLongValuesAreTruncated(t *testing.T) {
	result := &domain.ResultSet{
		Columns: []domain.ResultColumn{{Name: "body"}},
		Rows:    [][]any{{strings.Repeat("a", 5000)}},
	}

	encoded, _, err := Sample(result, 1)
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	if len(encoded) > 400 {
		t.Errorf("a 5000-character cell produced %d bytes", len(encoded))
	}
	if !strings.Contains(string(encoded), "truncated") {
		t.Error("truncation was not marked in the value")
	}
}

func TestDescribeReadsPlainly(t *testing.T) {
	cases := []struct {
		in   Disclosure
		want string
	}{
		{Disclosure{}, "nothing"},
		{Disclosure{TableCount: 1, ColumnCount: 4}, "1 table, 4 columns"},
		{Disclosure{TableCount: 12, ColumnCount: 90}, "12 tables, 90 columns"},
		{Disclosure{TableCount: 1, ColumnCount: 4, SampleRows: 5}, "1 table, 4 columns, 5 sample rows"},
	}

	for _, c := range cases {
		if got := Describe(c.in); got != c.want {
			t.Errorf("Describe(%+v) = %q, want %q", c.in, got, c.want)
		}
	}
}

package analysis

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const (
	MaxTables  = 150
	MaxColumns = 60
	MaxSample  = 5
	MaxBytes   = 96 << 10
)

// Disclosure is what actually left the machine, in terms a person can check.
// The architecture promises the UI will be explicit about this; a promise with
// no data behind it is not one, so every context built produces one of these
// and the frontend shows it.
type Disclosure struct {
	Tables       []string `json:"tables"`
	TableCount   int      `json:"tableCount"`
	ColumnCount  int      `json:"columnCount"`
	SampleRows   int      `json:"sampleRows"`
	IncludesData bool     `json:"includesData"`
	Bytes        int      `json:"bytes"`
	Truncated    bool     `json:"truncated"`
	Note         string   `json:"note,omitempty"`
}

type column struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Nullable   bool   `json:"nullable,omitempty"`
	PrimaryKey bool   `json:"pk,omitempty"`
	References string `json:"references,omitempty"`
	Comment    string `json:"comment,omitempty"`
}

type table struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind,omitempty"`
	Rows    int64    `json:"rows,omitempty"`
	Comment string   `json:"comment,omitempty"`
	Columns []column `json:"columns"`
	Elided  int      `json:"elidedColumns,omitempty"`
}

// Outline is the whole database reduced to names, types and keys.
//
// Values are never included here. That is the point: a schema outline tells the
// model what can be asked, and nothing about what anyone's rows contain.
func Outline(db *domain.Database, focus []domain.TableRef) (json.RawMessage, Disclosure, error) {
	if db == nil {
		return nil, Disclosure{}, driver.Errf(driver.CodeInvalidRequest, "no schema has been loaded")
	}

	wanted := map[string]bool{}
	for _, ref := range focus {
		wanted[ref.Schema+"."+ref.Name] = true
	}

	chosen := make([]domain.Table, 0, len(db.Tables))
	for _, t := range db.Tables {
		if len(wanted) > 0 && !wanted[t.Schema+"."+t.Name] {
			continue
		}
		chosen = append(chosen, t)
	}

	// Largest first, so if the cap bites it keeps the tables a question is most
	// likely to be about rather than whichever sorted first.
	sort.SliceStable(chosen, func(i, j int) bool { return chosen[i].RowCount > chosen[j].RowCount })

	disclosure := Disclosure{TableCount: len(chosen)}
	if len(chosen) > MaxTables {
		chosen = chosen[:MaxTables]
		disclosure.Truncated = true
		disclosure.Note = fmt.Sprintf("only the %d largest tables were included", MaxTables)
	}

	out := make([]table, 0, len(chosen))
	for _, t := range chosen {
		entry := table{
			Name:    t.Schema + "." + t.Name,
			Kind:    t.Kind,
			Rows:    t.RowCount,
			Comment: t.Comment,
		}

		columns := t.Columns
		if len(columns) > MaxColumns {
			entry.Elided = len(columns) - MaxColumns
			columns = columns[:MaxColumns]
			disclosure.Truncated = true
		}

		for _, c := range columns {
			entry.Columns = append(entry.Columns, column{
				Name:       c.Name,
				Type:       c.DataType,
				Nullable:   c.Nullable,
				PrimaryKey: c.IsPrimaryKey,
				References: reference(c),
				Comment:    c.Comment,
			})
			disclosure.ColumnCount++
		}

		disclosure.Tables = append(disclosure.Tables, entry.Name)
		out = append(out, entry)
	}

	sort.Strings(disclosure.Tables)

	encoded, err := json.Marshal(map[string]any{
		"database": db.Name,
		"tables":   out,
	})
	if err != nil {
		return nil, Disclosure{}, driver.Wrap(driver.CodeInternal, err, "encode the schema outline")
	}

	if len(encoded) > MaxBytes {
		return nil, Disclosure{}, driver.Errf(driver.CodeInvalidRequest,
			"this schema is too large to send (%d KB). Open a table first so the question can be scoped to it.",
			len(encoded)/1024)
	}

	disclosure.Bytes = len(encoded)
	return encoded, disclosure, nil
}

func reference(c domain.Column) string {
	if c.References == nil {
		return ""
	}
	return c.References.Schema + "." + c.References.Table + "." + c.References.Column
}

// Detail is one table in full, for the summarise feature.
func Detail(db *domain.Database, ref domain.TableRef) (json.RawMessage, Disclosure, error) {
	outline, disclosure, err := Outline(db, []domain.TableRef{ref})
	if err != nil {
		return nil, Disclosure{}, err
	}
	if disclosure.TableCount == 0 {
		return nil, Disclosure{}, driver.Errf(driver.CodeUnknownTable,
			"no table called %q in the loaded schema", ref.Schema+"."+ref.Name)
	}
	return outline, disclosure, nil
}

// Sample turns rows into context, and is the only builder that moves anyone's
// actual data. It is never called unless the caller opted in, and the
// disclosure says plainly that it happened.
func Sample(result *domain.ResultSet, limit int) (json.RawMessage, int, error) {
	if result == nil || len(result.Rows) == 0 {
		return nil, 0, nil
	}
	if limit <= 0 || limit > MaxSample {
		limit = MaxSample
	}
	if limit > len(result.Rows) {
		limit = len(result.Rows)
	}

	names := make([]string, len(result.Columns))
	for i, c := range result.Columns {
		names[i] = c.Name
	}

	rows := make([]map[string]any, 0, limit)
	for _, row := range result.Rows[:limit] {
		entry := make(map[string]any, len(names))
		for i, value := range row {
			if i < len(names) {
				entry[names[i]] = redact(value)
			}
		}
		rows = append(rows, entry)
	}

	encoded, err := json.Marshal(rows)
	if err != nil {
		return nil, 0, driver.Wrap(driver.CodeInternal, err, "encode the sample rows")
	}
	return encoded, len(rows), nil
}

// A single cell can hold a whole document. Long values are cut so one blob
// cannot quietly become most of what gets sent.
func redact(value any) any {
	s, ok := value.(string)
	if !ok || len(s) <= 200 {
		return value
	}
	return s[:200] + "… (truncated)"
}

func Describe(d Disclosure) string {
	var parts []string

	switch d.TableCount {
	case 0:
	case 1:
		parts = append(parts, "1 table")
	default:
		parts = append(parts, fmt.Sprintf("%d tables", d.TableCount))
	}
	if d.ColumnCount > 0 {
		parts = append(parts, fmt.Sprintf("%d columns", d.ColumnCount))
	}
	if d.SampleRows > 0 {
		parts = append(parts, fmt.Sprintf("%d sample rows", d.SampleRows))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, ", ")
}

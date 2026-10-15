package postgres

import (
	"context"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func TestFilterEquality(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Filter: []domain.Filter{{Column: "id", Op: "eq", Value: 7}},
	})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) != 1 || got.Rows[0][0] != int32(7) {
		t.Fatalf("want exactly row 7, got %v", got.Rows)
	}
}

func TestFilterComparisons(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	// 250 rows, ids 1..250.
	cases := []struct {
		op    string
		value int
		want  int
	}{
		{"lte", 10, 10},  // 1..10
		{"lt", 10, 9},    // 1..9
		{"gte", 241, 10}, // 241..250
		{"gt", 241, 9},   // 242..250
		{"eq", 5, 1},
		{"neq", 5, 249},
	}

	for _, c := range cases {
		op, value, want := c.op, c.value, c.want

		got, err := conn.FetchRows(ctx, items(), domain.Page{
			Limit:  500,
			Filter: []domain.Filter{{Column: "id", Op: op, Value: value}},
		})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if len(got.Rows) != want {
			t.Errorf("%s %d: want %d rows, got %d", op, value, want, len(got.Rows))
		}
	}
}

func TestFilterLike(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "label", Op: "like", Value: "row-000%"}},
	})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) != 9 {
		t.Fatalf("want row-0001..0009, got %d rows", len(got.Rows))
	}
}

func TestFilterNullChecks(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	if _, err := conn.pool.Exec(ctx,
		"INSERT INTO "+pagedSchema+".items (id, label, score) VALUES (900, NULL, NULL)"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	nulls, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "label", Op: "isnull"}},
	})
	if err != nil {
		t.Fatalf("isnull: %v", err)
	}
	if len(nulls.Rows) != 1 {
		t.Fatalf("want the one NULL row, got %d", len(nulls.Rows))
	}

	rest, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "label", Op: "notnull"}},
	})
	if err != nil {
		t.Fatalf("notnull: %v", err)
	}
	if len(rest.Rows) != 250 {
		t.Fatalf("want the other 250, got %d", len(rest.Rows))
	}
}

func TestFiltersCombineWithAnd(t *testing.T) {
	conn := pagedFixture(t)

	got, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Limit: 500,
		Filter: []domain.Filter{
			{Column: "id", Op: "gt", Value: 10},
			{Column: "id", Op: "lte", Value: 20},
		},
	})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) != 10 {
		t.Fatalf("want 10 rows between the bounds, got %d", len(got.Rows))
	}
}

func TestFilterRejectsUnknownColumn(t *testing.T) {
	conn := pagedFixture(t)

	_, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Filter: []domain.Filter{{Column: "nope", Op: "eq", Value: 1}},
	})
	if got := driver.CodeOf(err); got != driver.CodeUnknownColumn {
		t.Fatalf("want %s, got %s (%v)", driver.CodeUnknownColumn, got, err)
	}
}

func TestFilterRejectsUnknownOperator(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	// An operator is looked up in a fixed table, never interpolated, so these
	// are rejected rather than reaching SQL.
	for _, op := range []string{"= 1 OR 1", "DROP", "", "regex"} {
		_, err := conn.FetchRows(ctx, items(), domain.Page{
			Filter: []domain.Filter{{Column: "id", Op: op, Value: 1}},
		})
		if got := driver.CodeOf(err); got != driver.CodeInvalidRequest {
			t.Errorf("%q: want %s, got %s", op, driver.CodeInvalidRequest, got)
		}
	}
}

func TestFilterValuesAreParameterised(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	// A value that would be catastrophic if interpolated. As a bound parameter
	// it is simply a string that matches nothing.
	got, err := conn.FetchRows(ctx, items(), domain.Page{
		Filter: []domain.Filter{{Column: "label", Op: "eq", Value: "'; DROP TABLE " + pagedSchema + ".items; --"}},
	})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(got.Rows) != 0 {
		t.Fatalf("want no matches, got %d", len(got.Rows))
	}

	still, err := conn.FetchRows(ctx, items(), domain.Page{Limit: 1})
	if err != nil || len(still.Rows) != 1 {
		t.Fatalf("the table should be untouched: %v", err)
	}
}

func TestFilterPagesConsistently(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	page := domain.Page{
		Limit:  40,
		Filter: []domain.Filter{{Column: "id", Op: "lte", Value: 100}},
	}

	seen := map[int32]bool{}
	for offset := 0; offset < 100; offset += 40 {
		page.Offset = offset
		got, err := conn.FetchRows(ctx, items(), page)
		if err != nil {
			t.Fatalf("offset %d: %v", offset, err)
		}
		for _, row := range got.Rows {
			id := row[0].(int32)
			if seen[id] {
				t.Fatalf("id %d appeared on more than one filtered page", id)
			}
			seen[id] = true
		}
	}

	if len(seen) != 100 {
		t.Fatalf("want the 100 matching rows exactly once, got %d", len(seen))
	}
}

func TestFilterMembership(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	in, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "id", Op: "in", Value: []any{1, 5, 9}}},
	})
	if err != nil {
		t.Fatalf("in: %v", err)
	}
	if len(in.Rows) != 3 {
		t.Fatalf("want 3 rows, got %d", len(in.Rows))
	}

	out, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "id", Op: "notin", Value: []any{1, 5, 9}}},
	})
	if err != nil {
		t.Fatalf("notin: %v", err)
	}
	if len(out.Rows) != 247 {
		t.Fatalf("want the other 247, got %d", len(out.Rows))
	}
}

func TestFilterMembershipCoercesStrings(t *testing.T) {
	conn := pagedFixture(t)

	// The UI sends values as strings; each is a scalar parameter, so Postgres
	// casts it to the column type. An array parameter would not.
	got, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "id", Op: "in", Value: []any{"2", "4"}}},
	})
	if err != nil {
		t.Fatalf("in: %v", err)
	}
	if len(got.Rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(got.Rows))
	}
}

func TestFilterMembershipNeedsValues(t *testing.T) {
	conn := pagedFixture(t)

	_, err := conn.FetchRows(context.Background(), items(), domain.Page{
		Filter: []domain.Filter{{Column: "id", Op: "in", Value: []any{}}},
	})
	if got := driver.CodeOf(err); got != driver.CodeInvalidRequest {
		t.Fatalf("want %s, got %s (%v)", driver.CodeInvalidRequest, got, err)
	}
}

func TestFilterTextSearch(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	cases := map[string]int{"contains": 9, "startswith": 9, "endswith": 1}
	values := map[string]string{"contains": "row-000", "startswith": "row-000", "endswith": "row-0007"}

	for op, want := range cases {
		got, err := conn.FetchRows(ctx, items(), domain.Page{
			Limit:  500,
			Filter: []domain.Filter{{Column: "label", Op: op, Value: values[op]}},
		})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if len(got.Rows) != want {
			t.Errorf("%s %q: want %d rows, got %d", op, values[op], want, len(got.Rows))
		}
	}
}

func TestFilterSearchTreatsWildcardsLiterally(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	if _, err := conn.pool.Exec(ctx,
		"INSERT INTO "+pagedSchema+".items VALUES (901, '50% off', 0)"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Unescaped, "%" would match all 251 rows.
	got, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "label", Op: "contains", Value: "50%"}},
	})
	if err != nil {
		t.Fatalf("contains: %v", err)
	}
	if len(got.Rows) != 1 {
		t.Fatalf("want the one literal match, got %d", len(got.Rows))
	}
}

func TestFilterNotContainsIncludesNulls(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	if _, err := conn.pool.Exec(ctx,
		"INSERT INTO "+pagedSchema+".items (id, label, score) VALUES (902, NULL, NULL)"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// A row with no value plainly does not contain "row-0001", so excluding it
	// would be the opposite of what the operator says.
	got, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "label", Op: "notcontains", Value: "row-0001"}},
	})
	if err != nil {
		t.Fatalf("notcontains: %v", err)
	}
	if len(got.Rows) != 250 {
		t.Fatalf("want 249 non-matching plus the NULL row, got %d", len(got.Rows))
	}
}

func TestFilterNotEqualIncludesNulls(t *testing.T) {
	conn := pagedFixture(t)
	ctx := context.Background()

	if _, err := conn.pool.Exec(ctx,
		"INSERT INTO "+pagedSchema+".items (id, label, score) VALUES (903, NULL, NULL)"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// IS DISTINCT FROM, not <>, so "not equal to row-0001" includes rows with
	// no value at all.
	got, err := conn.FetchRows(ctx, items(), domain.Page{
		Limit:  500,
		Filter: []domain.Filter{{Column: "label", Op: "neq", Value: "row-0001"}},
	})
	if err != nil {
		t.Fatalf("neq: %v", err)
	}
	if len(got.Rows) != 250 {
		t.Fatalf("want 249 others plus the NULL row, got %d", len(got.Rows))
	}
}

package domain

type Database struct {
	Name    string   `json:"name"`
	Version string   `json:"version,omitempty"`
	Schemas []string `json:"schemas"`
	Tables  []Table  `json:"tables"`
}

type Table struct {
	Schema   string   `json:"schema"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Columns  []Column `json:"columns"`
	RowCount int64    `json:"rowCount"`
	Comment  string   `json:"comment,omitempty"`
}

type Column struct {
	Name         string     `json:"name"`
	DataType     string     `json:"dataType"`
	Nullable     bool       `json:"nullable"`
	Default      *string    `json:"default,omitempty"`
	IsPrimaryKey bool       `json:"isPrimaryKey"`
	IsForeignKey bool       `json:"isForeignKey"`
	References   *Reference `json:"references,omitempty"`
	Position     int        `json:"position"`
	Comment      string     `json:"comment,omitempty"`
}

type Reference struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Column string `json:"column"`
}

type TableRef struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
}

type ResultSet struct {
	Columns      []ResultColumn `json:"columns"`
	Rows         [][]any        `json:"rows"`
	RowsAffected int64          `json:"rowsAffected"`
	DurationMS   int64          `json:"durationMs"`
	Truncated    bool           `json:"truncated"`
	Statements   int            `json:"statements"`
	Notices      []string       `json:"notices,omitempty"`
}

type ResultColumn struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
}

type Page struct {
	Limit  int      `json:"limit"`
	Offset int      `json:"offset"`
	SortBy string   `json:"sortBy,omitempty"`
	Desc   bool     `json:"desc,omitempty"`
	Filter []Filter `json:"filter,omitempty"`
}

type Filter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  any    `json:"value,omitempty"`
}

type ColumnValue struct {
	Column string `json:"column"`
	Value  any    `json:"value"`
}

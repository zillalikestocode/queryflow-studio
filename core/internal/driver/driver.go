package driver

import (
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
)

type Capability uint32

const (
	CapForeignKeys Capability = 1 << iota
	CapExplainAnalyze
	CapTransactions
	CapSchemas
	CapReadOnlyTx
	CapDDL
	CapRowComments
)

func (c Capability) Has(want Capability) bool { return c&want == want }

var capNames = []struct {
	c Capability
	n string
}{
	{CapForeignKeys, "foreign_keys"},
	{CapExplainAnalyze, "explain_analyze"},
	{CapTransactions, "transactions"},
	{CapSchemas, "schemas"},
	{CapReadOnlyTx, "read_only_tx"},
	{CapDDL, "ddl"},
	{CapRowComments, "row_comments"},
}

func (c Capability) Names() []string {
	out := []string{}
	for _, e := range capNames {
		if c.Has(e.c) {
			out = append(out, e.n)
		}
	}
	return out
}

type Statement struct {
	SQL      string `json:"sql"`
	Args     []any  `json:"args,omitempty"`
	ReadOnly bool   `json:"readOnly"`
	MaxRows  int    `json:"maxRows,omitempty"`
}

type Driver interface {
	Name() string
	Capabilities() Capability
	Open(ctx context.Context, dsn string) (Conn, error)
	Describe(dsn string) (Target, error)
}

type Target struct {
	User     string `json:"user"`
	Host     string `json:"host"`
	Port     uint16 `json:"port"`
	Database string `json:"database"`
}

func (t Target) String() string {
	out := t.Host
	if t.Port != 0 {
		out += ":" + strconv.FormatUint(uint64(t.Port), 10)
	}
	if t.Database != "" {
		out += "/" + t.Database
	}
	if t.User != "" {
		out = t.User + "@" + out
	}
	return out
}

type Conn interface {
	Introspect(ctx context.Context) (*domain.Database, error)
	Execute(ctx context.Context, stmt Statement) (*domain.ResultSet, error)
	FetchRows(ctx context.Context, ref domain.TableRef, page domain.Page) (*domain.ResultSet, error)
	UpdateRow(ctx context.Context, ref domain.TableRef, key []domain.ColumnValue, set map[string]any) (int64, error)
	Ping(ctx context.Context) error
	Close() error
}

type Explainer interface {
	Explain(ctx context.Context, sql string, analyze bool) (string, error)
}

type Exporter interface {
	ExportCSV(ctx context.Context, stmt Statement, out io.Writer) (int64, error)
}

// PageBuilder exposes the statement the pager would run, so an export can
// reuse it instead of reimplementing filtering and ordering.
type PageBuilder interface {
	PageStatement(ctx context.Context, ref domain.TableRef, page domain.Page) (Statement, error)
}

type Pinner interface {
	Pin(ctx context.Context) (Pinned, error)
}

// TxState is what the frontend needs to know about a hand-driven transaction
// on a pinned connection: nothing pending, changes awaiting commit, or a
// failed statement that has poisoned the transaction until it is rolled back.
type TxState string

const (
	TxNone   TxState = "none"
	TxOpen   TxState = "open"
	TxFailed TxState = "failed"
)

type Pinned interface {
	Execute(ctx context.Context, stmt Statement) (*domain.ResultSet, error)
	Healthy() bool
	Release()
	// TxState reports the state observed at the end of the last Execute, so it
	// is safe to call while a statement is in flight.
	TxState() TxState
}

var (
	mu       sync.RWMutex
	registry = map[string]Driver{}
)

func Register(d Driver, schemes ...string) {
	mu.Lock()
	defer mu.Unlock()
	for _, s := range schemes {
		registry[strings.ToLower(s)] = d
	}
}

func Registered() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(registry))
	for s := range registry {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func For(dsn string) (Driver, error) {
	scheme, err := SchemeOf(dsn)
	if err != nil {
		return schemeless(dsn, err)
	}
	mu.RLock()
	d, ok := registry[scheme]
	mu.RUnlock()
	if !ok {
		return nil, &Error{
			Code:    CodeUnsupportedScheme,
			Message: fmt.Sprintf("no driver for %q; supported: %s", scheme, strings.Join(Registered(), ", ")),
		}
	}
	return d, nil
}

func schemeless(dsn string, cause error) (Driver, error) {
	if !strings.Contains(dsn, "=") {
		return nil, cause
	}

	mu.RLock()
	defer mu.RUnlock()

	distinct := make([]Driver, 0, 1)
	for _, d := range registry {
		if !slices.Contains(distinct, d) {
			distinct = append(distinct, d)
		}
	}

	if len(distinct) != 1 {
		return nil, Errf(CodeInvalidDSN,
			"a connection string without a scheme is ambiguous with %d engines registered; use postgres://…", len(distinct))
	}
	return distinct[0], nil
}

func Open(ctx context.Context, dsn string) (Conn, error) {
	d, err := For(dsn)
	if err != nil {
		return nil, err
	}
	return d.Open(ctx, dsn)
}

func SchemeOf(dsn string) (string, error) {
	i := strings.Index(dsn, "://")
	if i <= 0 {
		return "", &Error{
			Code:    CodeInvalidDSN,
			Message: "connection string must start with a scheme, e.g. postgres://",
		}
	}
	return strings.ToLower(dsn[:i]), nil
}

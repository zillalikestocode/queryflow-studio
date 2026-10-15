package history

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const keepEntries = 5000

type Entry struct {
	ID           int64     `json:"id"`
	Target       string    `json:"target"`
	SQL          string    `json:"sql"`
	StartedAt    time.Time `json:"startedAt"`
	DurationMS   int64     `json:"durationMs"`
	RowCount     int       `json:"rowCount"`
	RowsAffected int64     `json:"rowsAffected"`
	ErrorCode    string    `json:"errorCode,omitempty"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
}

type Query struct {
	Search string `json:"search,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS queries (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	target         TEXT    NOT NULL DEFAULT '',
	sql            TEXT    NOT NULL,
	started_at     INTEGER NOT NULL,
	duration_ms    INTEGER NOT NULL DEFAULT 0,
	row_count      INTEGER NOT NULL DEFAULT -1,
	rows_affected  INTEGER NOT NULL DEFAULT -1,
	error_code     TEXT    NOT NULL DEFAULT '',
	error_message  TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS queries_started_at ON queries(started_at DESC);`

func Open(path string) (*Store, error) {
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, driver.Wrap(driver.CodeInternal, err, "could not locate the configuration directory")
		}
		path = filepath.Join(dir, "QueryFlow", "history.db")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not create the configuration directory")
	}

	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not open the history database")
	}

	// One connection. History is low-traffic, and serialising removes every
	// SQLITE_BUSY question rather than tuning around it.
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(context.Background(), schema); err != nil {
		_ = db.Close()
		return nil, driver.Wrap(driver.CodeInternal, err, "could not prepare the history database")
	}

	// The file holds query text, which routinely contains real values from a
	// WHERE clause. It never leaves the machine, and it is not world-readable.
	_ = os.Chmod(path, 0o600)

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Record(ctx context.Context, e Entry) error {
	if strings.TrimSpace(e.SQL) == "" {
		return nil
	}
	if e.StartedAt.IsZero() {
		e.StartedAt = time.Now()
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO queries (target, sql, started_at, duration_ms, row_count, rows_affected, error_code, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Target, e.SQL, e.StartedAt.UnixMilli(), e.DurationMS,
		e.RowCount, e.RowsAffected, e.ErrorCode, e.ErrorMessage)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not record the query")
	}

	return s.prune(ctx)
}

func (s *Store) prune(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM queries
		WHERE id <= (SELECT MAX(id) FROM queries) - ?`, keepEntries)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not trim the history")
	}
	return nil
}

func (s *Store) List(ctx context.Context, q Query) ([]Entry, error) {
	limit := q.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	offset := max(q.Offset, 0)

	where, args := "", []any{}
	if needle := strings.TrimSpace(q.Search); needle != "" {
		where = "WHERE sql LIKE ? ESCAPE '\\'"
		args = append(args, "%"+escapeLike(needle)+"%")
	}
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, target, sql, started_at, duration_ms, row_count, rows_affected, error_code, error_message
		FROM queries `+where+`
		ORDER BY started_at DESC, id DESC
		LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not read the history")
	}
	defer rows.Close()

	entries := []Entry{}
	for rows.Next() {
		var (
			e       Entry
			started int64
		)
		if err := rows.Scan(&e.ID, &e.Target, &e.SQL, &started, &e.DurationMS,
			&e.RowCount, &e.RowsAffected, &e.ErrorCode, &e.ErrorMessage); err != nil {
			return nil, driver.Wrap(driver.CodeInternal, err, "could not read a history entry")
		}

		e.StartedAt = time.UnixMilli(started)
		entries = append(entries, e)
	}

	if err := rows.Err(); err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not read the history")
	}

	return entries, nil
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM queries WHERE id = ?", id); err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not remove the history entry")
	}
	return nil
}

func (s *Store) Clear(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM queries"); err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not clear the history")
	}
	return nil
}

// escapeLike neutralises the wildcards a user's search text may contain, so
// searching for "100%" does not silently match everything.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

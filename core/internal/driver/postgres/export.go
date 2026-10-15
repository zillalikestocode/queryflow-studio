package postgres

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

var _ driver.Exporter = (*Conn)(nil)

// ExportCSV streams straight from the server to the writer. Nothing is
// materialised, so a table larger than memory exports fine — which is the
// whole reason export is not simply "write out the page you can see".
func (c *Conn) ExportCSV(ctx context.Context, stmt driver.Statement, out io.Writer) (int64, error) {
	if c.closed.Load() {
		return 0, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}
	if strings.TrimSpace(stmt.SQL) == "" {
		return 0, driver.Errf(driver.CodeQueryFailed, "the statement is empty")
	}

	pooled, err := c.pool.Acquire(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	defer pooled.Release()

	rows, err := pooled.Query(ctx, stmt.SQL, stmt.Args...)
	if err != nil {
		return 0, mapError(err)
	}
	defer rows.Close()

	writer := csv.NewWriter(out)

	fields := rows.FieldDescriptions()
	header := make([]string, len(fields))
	for i, field := range fields {
		header[i] = field.Name
	}
	if err := writer.Write(header); err != nil {
		return 0, driver.Wrap(driver.CodeInternal, err, "could not write the header")
	}

	record := make([]string, len(fields))
	var written int64

	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return written, mapError(err)
		}

		for i, value := range values {
			record[i] = csvField(normalizeValue(value))
		}
		if err := writer.Write(record); err != nil {
			return written, driver.Wrap(driver.CodeInternal, err, "could not write a row")
		}

		written++

		// Flushing periodically keeps memory flat and lets a cancelled export
		// leave a partial file rather than nothing.
		if written%1000 == 0 {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return written, driver.Wrap(driver.CodeInternal, err, "could not write to the file")
			}
		}
	}

	if err := rows.Err(); err != nil {
		return written, mapError(err)
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return written, driver.Wrap(driver.CodeInternal, err, "could not finish writing the file")
	}

	return written, nil
}

// csvField renders a value as text. NULL becomes an empty field, which is the
// CSV convention and is genuinely ambiguous with the empty string — CSV has no
// way to express the difference, so nothing is invented to paper over it.
func csvField(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	case time.Time:
		return typed.Format(time.RFC3339Nano)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(typed)
	}
}

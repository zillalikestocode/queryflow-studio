package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/session"
)

type exportParams struct {
	ConnectionID string          `json:"connectionId"`
	Path         string          `json:"path"`
	SQL          string          `json:"sql,omitempty"`
	Schema       string          `json:"schema,omitempty"`
	Table        string          `json:"table,omitempty"`
	SortBy       string          `json:"sortBy,omitempty"`
	Desc         bool            `json:"desc,omitempty"`
	Filter       []domain.Filter `json:"filter,omitempty"`
}

func (a *API) exportCSV(ctx context.Context, params json.RawMessage) (any, error) {
	var p exportParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ConnectionID == "" || p.Path == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "connectionId and path are required")
	}
	if p.SQL == "" && (p.Schema == "" || p.Table == "") {
		return nil, driver.Errf(driver.CodeInvalidRequest, "either sql, or schema and table, are required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return nil, err
	}

	exporter, ok := opened.Conn().(driver.Exporter)
	if !ok {
		return nil, driver.Errf(driver.CodeUnsupported, "this engine cannot export")
	}

	stmt, err := a.exportStatement(ctx, opened, p)
	if err != nil {
		return nil, err
	}

	// Written to a temporary file in the same directory and renamed on
	// success, so a failed or cancelled export never leaves a half-written
	// file where the user expects a complete one.
	temp := p.Path + ".part"

	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not create %s", filepath.Base(temp))
	}

	rows, exportErr := exporter.ExportCSV(ctx, stmt, file)
	closeErr := file.Close()

	if exportErr != nil {
		_ = os.Remove(temp)
		return nil, exportErr
	}
	if closeErr != nil {
		_ = os.Remove(temp)
		return nil, driver.Wrap(driver.CodeInternal, closeErr, "could not finish writing the file")
	}

	if err := os.Rename(temp, p.Path); err != nil {
		_ = os.Remove(temp)
		return nil, driver.Wrap(driver.CodeInternal, err, "could not save the file")
	}

	info, _ := os.Stat(p.Path)
	var size int64
	if info != nil {
		size = info.Size()
	}

	return map[string]any{"path": p.Path, "rows": rows, "bytes": size}, nil
}

func (a *API) exportStatement(ctx context.Context, opened *session.Session, p exportParams) (driver.Statement, error) {
	if p.SQL != "" {
		return driver.Statement{SQL: p.SQL}, nil
	}

	// Reuse the browser's own query builder so an exported table matches what
	// was on screen — same filters, same ordering — rather than a second,
	// subtly different query.
	builder, ok := opened.Conn().(driver.PageBuilder)
	if !ok {
		return driver.Statement{}, driver.Errf(driver.CodeUnsupported, "this engine cannot export a table")
	}

	return builder.PageStatement(ctx,
		domain.TableRef{Schema: p.Schema, Name: p.Table},
		domain.Page{SortBy: p.SortBy, Desc: p.Desc, Filter: p.Filter},
	)
}

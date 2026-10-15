package api

import (
	"context"
	"encoding/json"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/history"
)

func (a *API) listHistory(ctx context.Context, params json.RawMessage) (any, error) {
	var q history.Query
	if len(params) > 0 {
		if err := json.Unmarshal(params, &q); err != nil {
			return nil, driver.Wrap(driver.CodeInvalidRequest, err, "invalid params")
		}
	}

	return a.history.List(ctx, q)
}

func (a *API) deleteHistory(ctx context.Context, params json.RawMessage) (any, error) {
	var p struct {
		ID int64 `json:"id"`
	}
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ID == 0 {
		return nil, driver.Errf(driver.CodeInvalidRequest, "id is required")
	}
	if err := a.history.Delete(ctx, p.ID); err != nil {
		return nil, err
	}

	return map[string]any{"ok": true}, nil
}

func (a *API) clearHistory(ctx context.Context, _ json.RawMessage) (any, error) {
	if err := a.history.Clear(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

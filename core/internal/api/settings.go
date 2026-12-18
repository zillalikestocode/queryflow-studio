package api

import (
	"context"
	"encoding/json"
)

func (a *API) aiSettingsGet(_ context.Context, _ json.RawMessage) (any, error) {
	return a.ai.Get()
}

type aiSettingsParams struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	// Optional: omitted when only the model or provider changes, so the
	// frontend never has to hold the key after the first paste.
	Key string `json:"key,omitempty"`
}

func (a *API) aiSettingsSet(ctx context.Context, params json.RawMessage) (any, error) {
	var p aiSettingsParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	return a.ai.Set(ctx, p.Provider, p.Model, p.Key)
}

func (a *API) aiSettingsClear(_ context.Context, _ json.RawMessage) (any, error) {
	if err := a.ai.Clear(); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

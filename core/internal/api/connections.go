package api

import (
	"context"
	"encoding/json"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/session"
)

type saveConnectionParams struct {
	DSN  string `json:"dsn"`
	Name string `json:"name"`
}

func (a *API) saveConnection(_ context.Context, params json.RawMessage) (any, error) {
	var p saveConnectionParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.DSN == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "dsn is required")
	}

	engine, err := driver.For(p.DSN)
	if err != nil {
		return nil, err
	}

	target, err := engine.Describe(p.DSN)
	if err != nil {
		return nil, err
	}

	profile, err := a.profiles.Add(p.Name, engine.Name(), target)
	if err != nil {
		return nil, err
	}

	if err := a.secrets.Set(profile.ID, p.DSN); err != nil {
		_ = a.profiles.Delete(profile.ID)
		return nil, err
	}

	return profile, nil
}

func (a *API) listSavedConnections(_ context.Context, _ json.RawMessage) (any, error) {
	return a.profiles.List()
}

type profileParams struct {
	ProfileID string `json:"profileId"`
	Name      string `json:"name"`
}

func (a *API) openSavedConnection(ctx context.Context, params json.RawMessage) (any, error) {
	var p profileParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ProfileID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "profileId is required")
	}

	profile, err := a.profiles.Get(p.ProfileID)
	if err != nil {
		return nil, err
	}

	dsn, err := a.secrets.Get(profile.ID)
	if err != nil {
		return nil, err
	}

	opened, err := a.sessions.Open(ctx, session.OpenParams{DSN: dsn, Name: profile.Name})
	if err != nil {
		return nil, err
	}

	_ = a.profiles.Touch(profile.ID)

	return opened, nil
}

func (a *API) renameSavedConnection(_ context.Context, params json.RawMessage) (any, error) {
	var p profileParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ProfileID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "profileId is required")
	}
	if err := a.profiles.Rename(p.ProfileID, p.Name); err != nil {
		return nil, err
	}

	return map[string]any{"ok": true}, nil
}

func (a *API) forgetSavedConnection(_ context.Context, params json.RawMessage) (any, error) {
	var p profileParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.ProfileID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "profileId is required")
	}

	if err := a.profiles.Delete(p.ProfileID); err != nil {
		return nil, err
	}
	if err := a.secrets.Delete(p.ProfileID); err != nil {
		return nil, err
	}

	return map[string]any{"ok": true}, nil
}

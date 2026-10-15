package api

import (
	"context"
	"encoding/json"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func (a *API) requireAccount() error {
	if a.account == nil {
		return driver.Errf(driver.CodeUnsupported, "accounts are not available on this build")
	}
	return nil
}

type signInParams struct {
	Provider string `json:"provider"`
}

func (a *API) signIn(ctx context.Context, params json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}

	var p signInParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.Provider == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "provider is required")
	}

	return a.account.SignIn(ctx, p.Provider)
}

type emailParams struct {
	Email string `json:"email"`
}

func (a *API) requestSignInCode(ctx context.Context, params json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}

	var p emailParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.Email == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "email is required")
	}

	if err := a.account.RequestCode(ctx, p.Email); err != nil {
		return nil, err
	}
	return map[string]any{"sent": true}, nil
}

type verifyCodeParams struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

func (a *API) verifySignInCode(ctx context.Context, params json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}

	var p verifyCodeParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.Email == "" || p.Code == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "email and code are both required")
	}

	return a.account.VerifyCode(ctx, p.Email, p.Code)
}

func (a *API) signOut(ctx context.Context, _ json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}
	if err := a.account.SignOut(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"signedIn": false}, nil
}

// Never an error when simply signed out — the frontend asks this on every
// launch, and "not signed in" is an ordinary answer, not a failure.
func (a *API) accountStatus(ctx context.Context, _ json.RawMessage) (any, error) {
	if a.account == nil {
		return map[string]any{"signedIn": false}, nil
	}
	return a.account.Status(ctx)
}

func (a *API) listPlans(ctx context.Context, _ json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}
	plans, err := a.account.Plans(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"plans": plans}, nil
}

type checkoutParams struct {
	PlanID string `json:"planId"`
}

func (a *API) startCheckout(ctx context.Context, params json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}

	var p checkoutParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	if p.PlanID == "" {
		return nil, driver.Errf(driver.CodeInvalidRequest, "planId is required")
	}

	return a.account.StartCheckout(ctx, p.PlanID)
}

// Returns the refreshed status rather than an empty ack: the frontend's only
// use for the result is to redraw the plan, and one round trip beats two.
func (a *API) cancelSubscription(ctx context.Context, _ json.RawMessage) (any, error) {
	if err := a.requireAccount(); err != nil {
		return nil, err
	}
	if err := a.account.CancelSubscription(ctx); err != nil {
		return nil, err
	}
	return a.account.Status(ctx)
}

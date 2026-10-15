package account

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

// Plan mirrors cloud's store.Plan by hand — core never imports cloud.
// Prices is keyed by ISO currency with decimal-string amounts; empty means
// the plan is not for sale (free, enterprise).
type Plan struct {
	ID                 string            `json:"id"`
	Tier               string            `json:"tier"`
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	Prices             map[string]string `json:"prices,omitempty"`
	BillingInterval    string            `json:"billingInterval,omitempty"`
	PromptLimitMonthly int               `json:"promptLimitMonthly"`
}

type Checkout struct {
	URL string `json:"url"`
	ID  string `json:"checkoutId"`
}

// launch is a variable so tests can intercept the browser hop; the real app
// always goes through openBrowser.
var launch = openBrowser

// Plans is public on the cloud — it is the pricing page's data — so no token
// is attached, and a signed-out user can browse plans before signing in.
func (m *Manager) Plans(ctx context.Context) ([]Plan, error) {
	var out struct {
		Plans []Plan `json:"plans"`
	}
	if err := m.cloud.get(ctx, "/v1/plans", "", &out); err != nil {
		return nil, err
	}
	return out.Plans, nil
}

// StartCheckout asks the cloud for a hosted checkout page and opens it in the
// system browser. Payment completes there; the cloud learns of it via the
// provider's webhook, so the caller should re-poll Status afterwards rather
// than expect a result here. The URL is returned as well so the UI can offer
// a "didn't open?" fallback link.
func (m *Manager) StartCheckout(ctx context.Context, planID string) (Checkout, error) {
	token, err := m.Token(ctx)
	if err != nil {
		return Checkout{}, err
	}

	payload, _ := json.Marshal(map[string]string{"planId": planID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		m.cloud.base+"/v1/billing/checkout", bytes.NewReader(payload))
	if err != nil {
		return Checkout{}, driver.Wrap(driver.CodeInternal, err, "build request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	var out struct {
		Checkout Checkout `json:"checkout"`
	}
	if err := m.cloud.do(req, &out); err != nil {
		return Checkout{}, err
	}
	if out.Checkout.URL == "" {
		return Checkout{}, driver.Errf(driver.CodeUpstream, "the service returned no checkout page")
	}

	if err := launch(out.Checkout.URL); err != nil {
		return Checkout{}, err
	}
	return out.Checkout, nil
}

// CancelSubscription stops renewal at the end of the paid period; the cloud
// decides whether that means telling the provider (USD subscription) or just
// flagging the row (NGN prepaid). Nothing is returned: the new state comes
// from Status, which is what the caller must re-read anyway.
func (m *Manager) CancelSubscription(ctx context.Context) error {
	token, err := m.Token(ctx)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		m.cloud.base+"/v1/billing/cancel", nil)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "build request")
	}
	req.Header.Set("Authorization", "Bearer "+token)

	var out struct {
		Status string `json:"status"`
	}
	return m.cloud.do(req, &out)
}

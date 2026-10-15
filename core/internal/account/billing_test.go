package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

// cancelCount is reset per billingServer; a package-level pointer keeps the
// helper's signature stable for the checkout tests that ignore it.
var cancelCount *int

func billingServer(t *testing.T) (*Manager, *fakeServer, *string) {
	t.Helper()
	m, srv, _ := testManager(t)

	// The fake's mux is sealed inside newFakeServer, so billing routes hang
	// off a second server that the manager's cloud client is pointed at.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/plans", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("plans is public; got Authorization %q", r.Header.Get("Authorization"))
		}
		json.NewEncoder(w).Encode(map[string]any{"plans": []map[string]any{
			{"id": "free", "tier": "free", "name": "Free", "promptLimitMonthly": 10},
			{"id": "pro-monthly", "tier": "pro", "name": "Pro", "prices": map[string]string{"USD": "12.00"}, "billingInterval": "month", "promptLimitMonthly": 200},
		}})
	})
	mux.HandleFunc("POST /v1/billing/checkout", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access-") {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "unauthenticated", "message": "no"}})
			return
		}
		var body struct {
			PlanID string `json:"planId"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		json.NewEncoder(w).Encode(map[string]any{"checkout": map[string]any{
			"url": "https://pay.example.test/" + body.PlanID, "checkoutId": "chk_1",
		}})
	})
	var cancelled int
	mux.HandleFunc("POST /v1/billing/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access-") {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "unauthenticated", "message": "no"}})
			return
		}
		cancelled++
		json.NewEncoder(w).Encode(map[string]any{"status": "cancelled"})
	})
	cancelCount = &cancelled
	billing := httptest.NewServer(mux)
	t.Cleanup(billing.Close)
	m.cloud = newCloud(billing.URL)

	var opened string
	prev := launch
	launch = func(u string) error { opened = u; return nil }
	t.Cleanup(func() { launch = prev })

	return m, srv, &opened
}

func TestPlansNeedNoSession(t *testing.T) {
	m, _, _ := billingServer(t)

	plans, err := m.Plans(context.Background())
	if err != nil {
		t.Fatalf("plans: %v", err)
	}
	if len(plans) != 2 || plans[1].Prices["USD"] != "12.00" {
		t.Fatalf("unexpected plans: %+v", plans)
	}
}

func TestCheckoutOpensTheHostedPage(t *testing.T) {
	m, _, opened := billingServer(t)
	if _, err := m.VerifyCode(context.Background(), "ada@example.test", "424242"); err != nil {
		t.Fatalf("sign in: %v", err)
	}

	got, err := m.StartCheckout(context.Background(), "pro-monthly")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if got.URL != "https://pay.example.test/pro-monthly" || *opened != got.URL {
		t.Fatalf("url=%q opened=%q", got.URL, *opened)
	}
}

// Negative control: signed out, nothing must reach the browser.
func TestCheckoutSignedOutOpensNothing(t *testing.T) {
	m, _, opened := billingServer(t)

	_, err := m.StartCheckout(context.Background(), "pro-monthly")
	if driver.CodeOf(err) != driver.CodeUnauthenticated {
		t.Fatalf("want unauthenticated, got %v", err)
	}
	if *opened != "" {
		t.Fatalf("browser opened to %q while signed out", *opened)
	}
}

func TestCancelHitsTheCloudWithAToken(t *testing.T) {
	m, _, _ := billingServer(t)
	if _, err := m.VerifyCode(context.Background(), "ada@example.test", "424242"); err != nil {
		t.Fatalf("sign in: %v", err)
	}

	if err := m.CancelSubscription(context.Background()); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if *cancelCount != 1 {
		t.Fatalf("cancel endpoint hit %d times, want 1", *cancelCount)
	}
}

// Negative control: signed out, the request must be refused locally rather
// than sent without a token for the cloud to bounce.
func TestCancelSignedOutSendsNothing(t *testing.T) {
	m, _, _ := billingServer(t)

	err := m.CancelSubscription(context.Background())
	if driver.CodeOf(err) != driver.CodeUnauthenticated {
		t.Fatalf("want unauthenticated, got %v", err)
	}
	if *cancelCount != 0 {
		t.Fatalf("cancel endpoint hit while signed out")
	}
}

package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
)

// newTestService points every provider at one httptest server.
func newTestService(t *testing.T, status int, body string, seen func(*http.Request, map[string]any)) (*Service, *secrets.Memory) {
	t.Helper()
	base := provider(t, status, body, seen)
	store := secrets.NewMemory()
	s := NewService(store)
	s.baseURL = func(Provider) string { return base }
	return s, store
}

func storedJSON(t *testing.T, store *secrets.Memory) map[string]string {
	t.Helper()
	raw, err := store.Get(settingsID)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGetUnconfigured(t *testing.T) {
	s, _ := newTestService(t, 200, `{}`, nil)
	got, err := s.Get()
	if err != nil || got.Configured {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestSetValidatesAndStores(t *testing.T) {
	var auth string
	s, store := newTestService(t, 200, `{}`, func(r *http.Request, _ map[string]any) { auth = r.Header.Get("Authorization") })
	got, err := s.Set(context.Background(), "openai", "gpt-x", "  k\n")
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer k" {
		t.Fatalf("validation auth = %q", auth)
	}
	if want := (Settings{Provider: "openai", Model: "gpt-x", Configured: true}); got != want {
		t.Fatalf("got %+v", got)
	}
	if m := storedJSON(t, store); m["key"] != "k" || m["provider"] != "openai" || m["model"] != "gpt-x" {
		t.Fatalf("stored %v", m)
	}
	js, _ := json.Marshal(got)
	if strings.Contains(string(js), `"k"`) {
		t.Fatalf("settings leak key: %s", js)
	}
}

func TestSetBadKeyNotStored(t *testing.T) {
	s, _ := newTestService(t, 401, `{}`, nil)
	if _, err := s.Set(context.Background(), "openai", "", "bad"); driver.CodeOf(err) != driver.CodeAIKeyInvalid {
		t.Fatalf("err %v", err)
	}
	if got, _ := s.Get(); got.Configured {
		t.Fatal("bad key was stored")
	}
}

func TestSetUnknownProvider(t *testing.T) {
	s, _ := newTestService(t, 200, `{}`, nil)
	if _, err := s.Set(context.Background(), "anthropic", "", "k"); driver.CodeOf(err) != driver.CodeInvalidRequest {
		t.Fatalf("err %v", err)
	}
}

func TestSetModelOnlyKeepsKey(t *testing.T) {
	s, store := newTestService(t, 200, `{}`, nil)
	if _, err := s.Set(context.Background(), "openai", "a", "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set(context.Background(), "openai", "b", ""); err != nil {
		t.Fatal(err)
	}
	if m := storedJSON(t, store); m["key"] != "k" || m["model"] != "b" {
		t.Fatalf("stored %v", m)
	}
}

// The stored key belongs to one provider and must never be sent to another.
func TestSetProviderChangeNeedsNewKey(t *testing.T) {
	calls := 0
	s, store := newTestService(t, 200, `{}`, func(*http.Request, map[string]any) { calls++ })
	if _, err := s.Set(context.Background(), "openai", "a", "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set(context.Background(), "openrouter", "", ""); driver.CodeOf(err) != driver.CodeAINotConfigured {
		t.Fatalf("err %v", err)
	}
	if calls != 1 {
		t.Fatalf("the OpenAI key was sent to OpenRouter (%d calls)", calls)
	}
	if m := storedJSON(t, store); m["provider"] != "openai" || m["key"] != "k" {
		t.Fatalf("stored %v", m)
	}
}

func TestSetWithoutKeyWhenUnconfigured(t *testing.T) {
	s, _ := newTestService(t, 200, `{}`, nil)
	if _, err := s.Set(context.Background(), "openai", "", ""); driver.CodeOf(err) != driver.CodeAINotConfigured {
		t.Fatalf("err %v", err)
	}
}

func TestSetDefaultsModel(t *testing.T) {
	s, _ := newTestService(t, 200, `{}`, nil)
	got, err := s.Set(context.Background(), "openrouter", "  ", "k")
	if err != nil || got.Model != "openai/gpt-4.1-mini" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestRunUnconfigured(t *testing.T) {
	s, _ := newTestService(t, 200, `{}`, nil)
	_, err := s.Run(context.Background(), "generate", Input{Question: "q", Schema: json.RawMessage(`{}`)})
	if driver.CodeOf(err) != driver.CodeAINotConfigured {
		t.Fatalf("err %v", err)
	}
}

func TestRunUnknownStoredProvider(t *testing.T) {
	s, store := newTestService(t, 200, `{}`, nil)
	_ = store.Set(settingsID, `{"provider":"gone","model":"m","key":"k"}`)
	_, err := s.Run(context.Background(), "generate", Input{Question: "q", Schema: json.RawMessage(`{}`)})
	if driver.CodeOf(err) != driver.CodeAINotConfigured {
		t.Fatalf("err %v", err)
	}
	if got, _ := s.Get(); got.Configured {
		t.Fatal("unsupported provider reported as configured")
	}
}

func TestRunSendsStoredModel(t *testing.T) {
	var model any
	s, store := newTestService(t, 200, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`,
		func(_ *http.Request, b map[string]any) { model = b["model"] })
	_ = store.Set(settingsID, `{"provider":"openai","model":"m2","key":"k"}`)
	if _, err := s.Run(context.Background(), "generate", Input{Question: "q", Schema: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if model != "m2" {
		t.Fatalf("model %v", model)
	}
}

func TestClear(t *testing.T) {
	s, store := newTestService(t, 200, `{}`, nil)
	_ = store.Set(settingsID, `{"provider":"openai","model":"m","key":"k"}`)
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(); got.Configured {
		t.Fatal("still configured")
	}
}

package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/ai"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver/postgres"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
	"github.com/zillalikestocode/queryflow-studio/core/internal/session"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The whole bring-your-own-key path as the frontend drives it: refuse without
// a key, save one, answer from a real schema, then forget it. Only the
// provider's HTTP is faked, at the transport, so the real URLs are asserted.
func TestAIWithOwnKey(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run tests that need a database")
	}
	driver.Register(postgres.New(), "postgres", "postgresql")

	var urls []string
	var prompt string
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		urls = append(urls, r.Method+" "+r.URL.String())
		if got := r.Header.Get("Authorization"); got != "Bearer sk-or-test" {
			t.Errorf("Authorization = %q", got)
		}
		body := `{}`
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			prompt = string(raw)
			body = `{"choices":[{"finish_reason":"stop","message":{"content":"{\"sql\":\"select 1\"}"}}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	ctx := context.Background()
	sessions := session.NewManager()
	t.Cleanup(func() { _ = sessions.CloseAll() })
	opened, err := sessions.Open(ctx, session.OpenParams{DSN: dsn, Name: "t"})
	if err != nil {
		t.Fatal(err)
	}
	a := New(sessions, nil, nil, nil, ai.NewService(secrets.NewMemory()))
	ask, _ := json.Marshal(map[string]any{"connectionId": opened.ID, "feature": "generate", "question": "how many orders?"})

	if _, err := a.aiRun(ctx, ask); driver.CodeOf(err) != driver.CodeAINotConfigured {
		t.Fatalf("without a key: %v", err)
	}
	if len(urls) != 0 {
		t.Fatalf("called a provider without a key: %v", urls)
	}

	if _, err := a.aiSettingsSet(ctx, json.RawMessage(`{"provider":"openrouter","model":"","key":"sk-or-test"}`)); err != nil {
		t.Fatal(err)
	}
	out, err := a.aiRun(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `"data":{"sql":"select 1"}`) || strings.Contains(string(js), "sk-or-test") {
		t.Fatalf("result = %s", js)
	}
	if !strings.Contains(prompt, "how many orders?") || !strings.Contains(prompt, "openai/gpt-4.1-mini") {
		t.Fatalf("prompt = %s", prompt)
	}
	want := "GET https://openrouter.ai/api/v1/key POST https://openrouter.ai/api/v1/chat/completions"
	if got := strings.Join(urls, " "); got != want {
		t.Fatalf("urls = %s", got)
	}

	if _, err := a.aiSettingsClear(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := a.aiRun(ctx, ask); driver.CodeOf(err) != driver.CodeAINotConfigured {
		t.Fatalf("after clear: %v", err)
	}
}

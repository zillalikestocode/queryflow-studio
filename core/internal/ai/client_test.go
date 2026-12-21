package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func provider(t *testing.T, status int, body string, seen func(*http.Request, map[string]any)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			var got map[string]any
			_ = json.NewDecoder(r.Body).Decode(&got)
			seen(r, got)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

var testReq = Request{System: "s", User: "u", Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 10}

func TestCompleteSuccess(t *testing.T) {
	var path, auth string
	var body map[string]any
	base := provider(t, 200, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"sql\":\"select 1\"}"}}]}`,
		func(r *http.Request, b map[string]any) {
			path, auth, body = r.URL.Path, r.Header.Get("Authorization"), b
		})

	out, err := Complete(context.Background(), http.DefaultClient, base, "k", "m", testReq)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"sql":"select 1"}` {
		t.Fatalf("content = %s", out)
	}
	if path != "/chat/completions" || auth != "Bearer k" || body["model"] != "m" {
		t.Fatalf("path=%q auth=%q model=%v", path, auth, body["model"])
	}
	rf := body["response_format"].(map[string]any)
	if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["strict"] != true {
		t.Fatalf("response_format = %v", rf)
	}
}

func TestCompleteRefusal(t *testing.T) {
	base := provider(t, 200, `{"choices":[{"finish_reason":"stop","message":{"content":"","refusal":"no"}}]}`, nil)
	_, err := Complete(context.Background(), http.DefaultClient, base, "k", "m", testReq)
	var e *driver.Error
	if !asErr(err, &e) || e.Code != driver.CodeInvalidRequest || e.Details["refusal"] != "no" {
		t.Fatalf("err = %#v", err)
	}
}

func TestCompleteTruncated(t *testing.T) {
	base := provider(t, 200, `{"choices":[{"finish_reason":"length","message":{"content":"{\"sq"}}]}`, nil)
	_, err := Complete(context.Background(), http.DefaultClient, base, "k", "m", testReq)
	if driver.CodeOf(err) != driver.CodeUpstream {
		t.Fatalf("err = %v", err)
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{401, `{}`, driver.CodeAIKeyInvalid},
		{403, `{}`, driver.CodeAIKeyInvalid},
		{402, `{"error":{"message":"Insufficient credits"}}`, driver.CodeAIOutOfCredit},
		{429, `{"error":{"code":"insufficient_quota"}}`, driver.CodeAIOutOfCredit},
		{429, `{"error":{"code":"rate_limit_exceeded"}}`, driver.CodeAIRateLimited},
		{400, `{"error":{"message":"Invalid parameter: 'response_format' of type 'json_schema' is not supported with this model."}}`, driver.CodeAIModelUnsupported},
		{400, `{"error":{"message":"something else"}}`, driver.CodeUpstream},
		{404, `{"error":{"code":"model_not_found","message":"The model does not exist"}}`, driver.CodeAIModelUnsupported},
		{404, `{"error":{"code":404,"message":"No endpoints found for x/y."}}`, driver.CodeAIModelUnsupported},
		{400, `{"error":{"code":400,"message":"x/y is not a valid model ID"}}`, driver.CodeAIModelUnsupported},
		{500, `oops`, driver.CodeUpstream},
	}
	for _, c := range cases {
		base := provider(t, c.status, c.body, nil)
		_, err := Complete(context.Background(), http.DefaultClient, base, "k", "m", testReq)
		if got := driver.CodeOf(err); got != c.want {
			t.Errorf("%d %s: code = %q, want %q", c.status, c.body, got, c.want)
		}
	}
}

// Providers sometimes echo part of the key in their error message, so the
// message must never be passed through.
func TestKeyNeverInError(t *testing.T) {
	const key = "sk-secret-123"
	for _, status := range []int{400, 401, 402, 429, 500} {
		base := provider(t, status, `{"error":{"message":"bad key `+key+`","code":"`+key+`","type":"x"}}`, nil)
		_, err := Complete(context.Background(), http.DefaultClient, base, key, "m", testReq)
		js, _ := json.Marshal(err)
		if strings.Contains(fmt.Sprintf("%+v", err), key) || strings.Contains(string(js), key) {
			t.Fatalf("%d: key leaked: %v %s", status, err, js)
		}
	}
}

func TestPromptGenerateRequiresQuestion(t *testing.T) {
	_, err := Prompt("generate", Input{Schema: json.RawMessage(`{}`)})
	if driver.CodeOf(err) != driver.CodeInvalidRequest {
		t.Fatalf("err = %v", err)
	}
	req, err := Prompt("generate", Input{Question: "all users", Schema: json.RawMessage(`{"t":1}`)})
	if err != nil || !strings.Contains(req.User, "all users") || len(req.Schema) == 0 || req.System == "" {
		t.Fatalf("req = %+v err = %v", req, err)
	}
}

func TestPromptUnknownFeature(t *testing.T) {
	if _, err := Prompt("nope", Input{}); driver.CodeOf(err) != driver.CodeInvalidRequest {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateKey(t *testing.T) {
	var path string
	ok := provider(t, 200, `{"data":[]}`, func(r *http.Request, _ map[string]any) { path = r.URL.Path })
	if err := ValidateKey(context.Background(), http.DefaultClient, ok+"/models", "k"); err != nil || path != "/models" {
		t.Fatalf("err = %v path = %q", err, path)
	}
	bad := provider(t, 401, `{}`, nil)
	if err := ValidateKey(context.Background(), http.DefaultClient, bad+"/models", "k"); driver.CodeOf(err) != driver.CodeAIKeyInvalid {
		t.Fatalf("err = %v", err)
	}
}

// A restricted OpenAI key may be allowed to chat but not to list models. That
// is a 403 on /models, and the key itself is good.
func TestValidateKeyAcceptsRestrictedKey(t *testing.T) {
	base := provider(t, 403, `{"error":{"message":"insufficient permissions"}}`, nil)
	if err := ValidateKey(context.Background(), http.DefaultClient, base+"/models", "k"); err != nil {
		t.Fatalf("err = %v", err)
	}
}

// OpenRouter drops response_format for models that don't support it, so the
// answer can be prose with a 200.
func TestCompleteNonJSONAnswer(t *testing.T) {
	base := provider(t, 200, `{"choices":[{"finish_reason":"stop","message":{"content":"Sure! Here is your SQL"}}]}`, nil)
	_, err := Complete(context.Background(), http.DefaultClient, base, "k", "m", testReq)
	if driver.CodeOf(err) != driver.CodeAIModelUnsupported {
		t.Fatalf("err = %v", err)
	}
}

func asErr(err error, e **driver.Error) bool {
	if err == nil {
		return false
	}
	d, ok := err.(*driver.Error)
	*e = d
	return ok
}

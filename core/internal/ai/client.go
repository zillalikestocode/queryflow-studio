package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

// Provider is a base URL and a default model, not an interface: OpenRouter
// speaks the OpenAI chat-completions API, so one client serves both. A
// provider with a different wire format would add a Complete func field here.
type Provider struct {
	ID           string `json:"id"`
	BaseURL      string `json:"baseUrl"`
	DefaultModel string `json:"defaultModel"`
	// OpenRouter's /models is public and accepts any key, so each provider
	// names an endpoint that actually checks the key.
	ValidatePath string `json:"-"`
}

var Providers = map[string]Provider{
	"openai":     {ID: "openai", BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4.1-mini", ValidatePath: "/models"},
	"openrouter": {ID: "openrouter", BaseURL: "https://openrouter.ai/api/v1", DefaultModel: "openai/gpt-4.1-mini", ValidatePath: "/key"},
}

type Request struct {
	System    string
	User      string
	Schema    json.RawMessage
	MaxTokens int
}

// Complete sends one structured-output request. strict json_schema is the
// provider's guarantee that the reply matches the shape, so there is no
// fence-stripping or fallback parsing as there was in v1.
func Complete(ctx context.Context, hc *http.Client, baseURL, key, model string, req Request) (json.RawMessage, error) {
	if req.MaxTokens == 0 {
		req.MaxTokens = 4096
	}

	payload, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": req.System},
			{"role": "user", "content": req.User},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "respond",
				"strict": true,
				"schema": req.Schema,
			},
		},
		"max_completion_tokens": req.MaxTokens,
	})
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "encode the model request")
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "build the model request")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	// OpenRouter uses this to attribute traffic; OpenAI ignores it.
	httpReq.Header.Set("X-Title", "QueryFlow Studio")

	status, raw, err := send(hc, httpReq, key)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, providerError(status, raw)
	}

	var decoded struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string  `json:"content"`
				Refusal *string `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, driver.Wrap(driver.CodeUpstream, err, "the model returned something unexpected")
	}
	if len(decoded.Choices) == 0 {
		return nil, driver.Errf(driver.CodeUpstream, "the model returned no answer")
	}
	choice := decoded.Choices[0]

	// A refusal is its own field in structured-output mode; reporting it as
	// itself beats letting empty content look like a parse error.
	if choice.Message.Refusal != nil && *choice.Message.Refusal != "" {
		e := driver.Errf(driver.CodeInvalidRequest, "the model declined this request")
		e.Details = map[string]any{"refusal": *choice.Message.Refusal}
		return nil, e
	}
	// Truncated JSON can look well-formed up to the cut, so catch it here
	// rather than at the parse step.
	if choice.FinishReason == "length" {
		return nil, driver.Errf(driver.CodeUpstream, "the answer was cut off before it finished")
	}
	if choice.Message.Content == "" {
		return nil, driver.Errf(driver.CodeUpstream, "the model did not return a structured answer")
	}
	// OpenRouter silently drops response_format for models that don't support
	// it, so a 200 can carry prose. Unchecked, it would fail later as an
	// encoding error with no hint that the model is the problem.
	if !json.Valid([]byte(choice.Message.Content)) {
		return nil, driver.Errf(driver.CodeAIModelUnsupported, "this model can't return structured answers; pick another model")
	}
	return json.RawMessage(choice.Message.Content), nil
}

// ValidateKey makes one cheap authenticated call so a mistyped key is caught
// when it is saved rather than on the first real request.
func ValidateKey(ctx context.Context, hc *http.Client, url, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "build the validation request")
	}
	status, raw, err := send(hc, req, key)
	if err != nil {
		return err
	}
	// 403 means the key was recognised but may not list models, which is
	// normal for a restricted OpenAI key that can still chat. A wrong key is
	// a 401 on both providers.
	if status >= 400 && status != http.StatusForbidden {
		return providerError(status, raw)
	}
	return nil
}

func send(hc *http.Client, req *http.Request, key string) (int, []byte, error) {
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := hc.Do(req)
	if err != nil {
		// Check the context first: a cancelled request also surfaces as a
		// transport error, and calling it "unreachable" sends the user
		// chasing their network.
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return 0, nil, driver.Wrap(driver.CodeCanceled, ctxErr, "the request was cancelled")
		}
		return 0, nil, driver.Wrap(driver.CodeUpstream, err, "could not reach the AI provider")
	}
	defer resp.Body.Close()

	// 8 MiB: far above any structured answer, low enough that a misbehaving
	// proxy can't exhaust memory.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return 0, nil, driver.Wrap(driver.CodeUpstream, err, "could not read the AI provider's response")
	}
	return resp.StatusCode, raw, nil
}

// providerError maps a status to a stable code. The provider's own message is
// read for classification only and never returned: some providers echo part
// of the key back in it.
func providerError(status int, raw []byte) error {
	var envelope struct {
		Error struct {
			Code    any    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &envelope)
	code, _ := envelope.Error.Code.(string) // OpenRouter sends a number here.

	var e *driver.Error
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e = driver.Errf(driver.CodeAIKeyInvalid, "your API key was rejected")
	case status == http.StatusPaymentRequired,
		status == http.StatusTooManyRequests && code == "insufficient_quota":
		// Same status as rate limiting on OpenAI, but one needs a wait and
		// the other a top-up.
		e = driver.Errf(driver.CodeAIOutOfCredit, "your provider account is out of credit")
	case status == http.StatusTooManyRequests:
		e = driver.Errf(driver.CodeAIRateLimited, "the provider is rate limiting you; try again shortly")
	case status == http.StatusBadRequest && (strings.Contains(envelope.Error.Message, "response_format") ||
		strings.Contains(envelope.Error.Message, "json_schema")):
		e = driver.Errf(driver.CodeAIModelUnsupported, "this model can't return structured answers; pick another model")
	// A wrong model name: OpenAI answers 404, OpenRouter 404 or 400.
	case status == http.StatusNotFound,
		status == http.StatusBadRequest && strings.Contains(envelope.Error.Message, "not a valid model"):
		e = driver.Errf(driver.CodeAIModelUnsupported, "your provider doesn't offer this model; check its name in settings")
	default:
		e = driver.Errf(driver.CodeUpstream, "the AI provider returned an error (HTTP %d)", status)
	}
	e.Details = map[string]any{"status": status}
	return e
}

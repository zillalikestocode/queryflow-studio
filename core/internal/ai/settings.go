package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
	"github.com/zillalikestocode/queryflow-studio/core/internal/secrets"
)

// One keychain item holds provider, model and key together: one read, one
// delete, and no state where the key and its provider disagree. The cost is
// that changing the model rewrites the keychain item.
const settingsID = "ai-provider"

// Settings is the only shape that reaches the frontend. It has no key field,
// so the key cannot leak through a result by accident.
type Settings struct {
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Configured bool   `json:"configured"`
}

type stored struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Key      string `json:"key"`
}

type Service struct {
	store secrets.Store
	http  *http.Client
	// baseURL exists so tests can point a provider at httptest; production
	// always uses Provider.BaseURL.
	baseURL func(Provider) string
}

func NewService(store secrets.Store) *Service {
	return &Service{
		store: store,
		// 60s: a structured answer over a large schema can take tens of
		// seconds; the old 20s cloud timeout only covered our own hop.
		http:    &http.Client{Timeout: 60 * time.Second},
		baseURL: func(p Provider) string { return p.BaseURL },
	}
}

// load returns ok=false when nothing usable is stored, including a provider
// this build no longer supports.
func (s *Service) load() (stored, Provider, bool, error) {
	raw, err := s.store.Get(settingsID)
	if err != nil {
		if driver.CodeOf(err) == driver.CodeNotFound {
			return stored{}, Provider{}, false, nil
		}
		return stored{}, Provider{}, false, err
	}
	var st stored
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return stored{}, Provider{}, false, nil
	}
	p, ok := Providers[st.Provider]
	if !ok || st.Key == "" {
		return stored{}, Provider{}, false, nil
	}
	return st, p, true, nil
}

func (s *Service) Get() (Settings, error) {
	st, _, ok, err := s.load()
	if err != nil || !ok {
		return Settings{}, err
	}
	return Settings{Provider: st.Provider, Model: st.Model, Configured: true}, nil
}

// Set saves provider and model, and the key when one is given. An empty key
// keeps the stored one, so the model can change without re-pasting it.
func (s *Service) Set(ctx context.Context, provider, model, key string) (Settings, error) {
	p, ok := Providers[provider]
	if !ok {
		return Settings{}, driver.Errf(driver.CodeInvalidRequest, "unsupported AI provider %q", provider)
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = p.DefaultModel
	}

	// Keys are often pasted with a trailing newline; the provider would
	// reject that as an invalid key.
	key = strings.TrimSpace(key)
	if key == "" {
		prev, _, ok, err := s.load()
		if err != nil {
			return Settings{}, err
		}
		// A key belongs to one provider. Reusing it after a switch would send
		// an OpenAI key to OpenRouter, so a switch always needs a new one.
		if !ok || prev.Provider != provider {
			return Settings{}, driver.Errf(driver.CodeAINotConfigured, "enter an API key")
		}
		key = prev.Key
	}

	// Validated every save, so a key revoked since the last one is caught here.
	if err := ValidateKey(ctx, s.http, s.baseURL(p)+p.ValidatePath, key); err != nil {
		return Settings{}, err
	}

	raw, err := json.Marshal(stored{Provider: provider, Model: model, Key: key})
	if err != nil {
		return Settings{}, driver.Wrap(driver.CodeInternal, err, "encode AI settings")
	}
	if err := s.store.Set(settingsID, string(raw)); err != nil {
		return Settings{}, err
	}
	return Settings{Provider: provider, Model: model, Configured: true}, nil
}

func (s *Service) Clear() error {
	return s.store.Delete(settingsID)
}

// Run builds the prompt for one feature and sends it with the stored key.
func (s *Service) Run(ctx context.Context, feature string, in Input) (json.RawMessage, error) {
	st, p, ok, err := s.load()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, driver.Errf(driver.CodeAINotConfigured, "set up an AI provider to use this")
	}
	req, err := Prompt(feature, in)
	if err != nil {
		return nil, err
	}
	return Complete(ctx, s.http, s.baseURL(p), st.Key, st.Model, req)
}

package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/ai"
	"github.com/zillalikestocode/queryflow-studio/core/internal/analysis"
	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

type aiParams struct {
	ConnectionID   string `json:"connectionId"`
	Feature        string `json:"feature"`
	Question       string `json:"question,omitempty"`
	SQL            string `json:"sql,omitempty"`
	Schema         string `json:"schema,omitempty"`
	Table          string `json:"table,omitempty"`
	IncludeSamples bool   `json:"includeSamples,omitempty"`
	SampleRows     int    `json:"sampleRows,omitempty"`
}

// What gets sent, described so the frontend can show it. The architecture
// promises the UI will be explicit about what leaves the machine; returning the
// context alongside the disclosure is what lets it keep that promise rather
// than assert it.
type aiPayload struct {
	Feature    string              `json:"feature"`
	Input      map[string]any      `json:"input"`
	Disclosure analysis.Disclosure `json:"disclosure"`
	Summary    string              `json:"summary"`
}

// build gathers context locally. Every query it runs is against the user's own
// connection; nothing here talks to the cloud.
func (a *API) build(ctx context.Context, p aiParams) (aiPayload, error) {
	if p.ConnectionID == "" || p.Feature == "" {
		return aiPayload{}, driver.Errf(driver.CodeInvalidRequest, "connectionId and feature are required")
	}

	opened, err := a.sessions.Get(p.ConnectionID)
	if err != nil {
		return aiPayload{}, err
	}

	schema, err := opened.Conn().Introspect(ctx)
	if err != nil {
		return aiPayload{}, err
	}

	input := map[string]any{}
	var disclosure analysis.Disclosure

	switch p.Feature {
	case "generate":
		if p.Question == "" {
			return aiPayload{}, driver.Errf(driver.CodeInvalidRequest, "question is required")
		}

		var focus []domain.TableRef
		if p.Table != "" {
			focus = append(focus, domain.TableRef{Schema: p.Schema, Name: p.Table})
		}

		outline, d, err := analysis.Outline(schema, focus)
		if err != nil {
			return aiPayload{}, err
		}
		input["question"] = p.Question
		input["schema"] = json.RawMessage(outline)
		disclosure = d

	case "query_explainer":
		if p.SQL == "" {
			return aiPayload{}, driver.Errf(driver.CodeInvalidRequest, "sql is required")
		}

		outline, d, err := analysis.Outline(schema, nil)
		if err != nil {
			return aiPayload{}, err
		}
		input["sql"] = p.SQL
		input["schema"] = json.RawMessage(outline)
		disclosure = d

	case "auto_summarize":
		if p.Table == "" {
			return aiPayload{}, driver.Errf(driver.CodeInvalidRequest, "table is required")
		}

		ref := domain.TableRef{Schema: p.Schema, Name: p.Table}
		detail, d, err := analysis.Detail(schema, ref)
		if err != nil {
			return aiPayload{}, err
		}
		input["table"] = json.RawMessage(detail)
		disclosure = d

		// Rows are the only thing here that is anyone's actual data, so they
		// move only when asked for, never by default.
		if p.IncludeSamples {
			rows, err := opened.Conn().FetchRows(ctx, ref, domain.Page{Limit: analysis.MaxSample})
			if err != nil {
				return aiPayload{}, err
			}

			sample, n, err := analysis.Sample(rows, p.SampleRows)
			if err != nil {
				return aiPayload{}, err
			}
			if n > 0 {
				input["sample"] = json.RawMessage(sample)
				disclosure.SampleRows = n
				disclosure.IncludesData = true
			}
		}

	default:
		return aiPayload{}, driver.Errf(driver.CodeInvalidRequest,
			"%q cannot gather context locally yet", p.Feature)
	}

	return aiPayload{
		Feature:    p.Feature,
		Input:      input,
		Disclosure: disclosure,
		Summary:    analysis.Describe(disclosure),
	}, nil
}

// aiPreview builds the context and returns it without sending anything, so the
// user can see exactly what a request would share before it is made.
func (a *API) aiPreview(ctx context.Context, params json.RawMessage) (any, error) {
	var p aiParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}
	return a.build(ctx, p)
}

func (a *API) aiRun(ctx context.Context, params json.RawMessage) (any, error) {
	var p aiParams
	if err := decodeParams(params, &p); err != nil {
		return nil, err
	}

	// Checked before building context so an unconfigured app doesn't run
	// introspection queries it can't use.
	settings, err := a.ai.Get()
	if err != nil {
		return nil, err
	}
	if !settings.Configured {
		return nil, driver.Errf(driver.CodeAINotConfigured, "set up an AI provider to use this")
	}

	payload, err := a.build(ctx, p)
	if err != nil {
		return nil, err
	}

	// build produces a loose map for the disclosure; a JSON round trip turns
	// it into ai.Input without a second hand-written mapping to keep in step.
	raw, err := json.Marshal(payload.Input)
	if err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "encode AI input")
	}
	var in ai.Input
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "decode AI input")
	}

	start := time.Now()
	data, err := a.ai.Run(ctx, p.Feature, in)
	if err != nil {
		return nil, err
	}

	// The disclosure travels back with the answer, so the UI can show what was
	// shared next to what came of it rather than only before the fact.
	return map[string]any{
		"result": map[string]any{
			"feature": p.Feature,
			"model":   settings.Model,
			"data":    data,
			"tookMs":  time.Since(start).Milliseconds(),
		},
		"disclosure": payload.Disclosure,
		"summary":    payload.Summary,
	}, nil
}

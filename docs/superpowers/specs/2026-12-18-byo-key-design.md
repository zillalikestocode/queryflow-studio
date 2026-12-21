# Bring-your-own AI key — design

Date: 2026-12-18. Status: awaiting approval.

## Intent

QueryFlow Studio becomes a fully open-source, self-contained desktop app. Sign-in, accounts,
plans, quotas and billing are removed. A user who wants the AI features pastes their own
OpenAI or OpenRouter API key; the local core calls the provider directly. The hosted cloud
service is shut down completely — there are no paying users to migrate.

Why: with no tiers there is nothing for the cloud to do except proxy model calls, and a
proxy that holds our key is a cost and an operational burden the open-source app does not
need. Calling the provider from the user's machine also removes the last network hop that
isn't the user's own database or the user's own AI provider.

## Goals

- Every AI feature (`generate`, `query_explainer`, `auto_summarize`) works with a user-supplied key.
- Providers: OpenAI and OpenRouter only.
- The key is stored in the OS keychain and never returned to the frontend.
- No code path in core or desktop references the cloud, Supabase, accounts, plans or billing.
- The disclosure/preview flow ("here is exactly what will be sent") is unchanged.

## Non-goals

- Anthropic, Gemini, Ollama or other providers (cheap to add later — see Approaches).
- Usage tracking, spend limits or token counting.
- Keeping the cloud repo buildable or in sync.

## Anti-goals

- The key ever reaching the webview, logs, error details or history.
- A user without a key losing any non-AI functionality, or being nagged on launch.
- Silently degrading answers: if a model can't do structured output, say so; don't guess-parse.

## Constraints

- `core` stays free of `cloud` imports (moot after deletion, but the AI package is a port, not a copy-with-imports).
- Errors use the existing `driver.Error{Code, Message, Details}` envelope; the frontend interprets `code` in one place (`Problem.svelte`).
- Transport stays JSON-RPC over stdin/stdout; the only new outbound traffic is HTTPS to the chosen provider.
- Uncommitted work in `QueryEditor.svelte`, `app.css` and `+page.svelte` (resizable editor) predates this change and must not be swept into its commits.

## Approaches

**A — port the cloud's AI layer into core, one OpenAI-compatible client (chosen).**
OpenRouter implements the OpenAI chat-completions API, so "provider" is only a base URL and
a default model. One client, one request shape. Cost: prompts become public; OpenRouter
models without `json_schema` support fail with a clear error.

**B — one client per provider behind an interface.** Rejected: today both would be the same
code. Worth it only when a non-OpenAI-shaped provider (Anthropic native, Gemini) is real; at
that point the provider table grows a `Complete` func field — a small change.

**C — call the model from the Svelte frontend.** Rejected: puts the key in the webview,
forces the CSP open to external hosts, and duplicates context-building that core owns.

The user picked A.

## Design

### Core: new `core/internal/ai` package

Ported from `cloud/internal/ai/{registry.go,openai.go}`:

- `registry.go` — the `house` preamble and the three `Feature`s (slug, system prompt, JSON
  schema, max tokens, `Build`). Drop `Cost` and the tier-matrix check in `register`; replace
  `apierr` with `driver.Errf`/`driver.Wrap`. Prompt text moves verbatim, including the
  "Request, not question" fix.
- `client.go` — the OpenAI-compatible `Complete(ctx, Request) (json.RawMessage, error)`,
  ported as-is (strict `json_schema` response format, refusal and `finish_reason == "length"`
  handling, 8 MiB response cap). HTTP timeout: 60 s (model calls are slower than the old
  20 s cloud timeout covered).
- Provider table, a plain map, not an interface:

  | id           | base URL                                      | default model        |
  | ------------ | --------------------------------------------- | -------------------- |
  | `openai`     | `https://api.openai.com/v1/chat/completions`  | `gpt-4.1-mini`       |
  | `openrouter` | `https://openrouter.ai/api/v1/chat/completions` | `openai/gpt-4.1-mini` |

  `gpt-4.1-mini` because it is what the cloud runs today, so the prompts are already tuned for it.
- Settings: `{provider, model, key}` stored as one JSON value in the existing
  `secrets.Store` under id `ai-provider`. One keychain item rather than key-in-keychain plus
  config-in-a-file: one read, one delete, nothing half-configured. Cost accepted: changing
  the model rewrites the keychain item.
- `Run(ctx, feature string, input map[string]any) (json.RawMessage, error)` — load settings
  (→ `ai_not_configured` if absent), look up the feature, `Build`, `Complete`.
- Provider error mapping (status → code), messages written for someone who owns the key:
  - 401/403 → `ai_key_invalid` ("your API key was rejected")
  - 402, or 429 with `insufficient_quota` → `ai_out_of_credit`
  - 429 otherwise → `ai_rate_limited`
  - 400 mentioning `response_format`/`json_schema` → `ai_model_unsupported` ("this model can't return structured answers; pick another")
  - anything else → `upstream_failed`
  The key is never placed in `Details`.

New codes go in `core/internal/driver/errors.go`. `CodeUnauthenticated` is deleted if no
remaining caller uses it.

### Core: RPC surface

Removed: `sign_in`, `request_sign_in_code`, `verify_sign_in_code`, `sign_out`,
`account_status`, `list_plans`, `start_checkout`, `cancel_subscription`.

Added:
- `ai_settings_get` → `{configured: bool, provider, model}`. Never the key.
- `ai_settings_set {provider, model, key?}` → validates provider id; if `key` is given,
  makes one `GET {base}/models` with it and rejects with `ai_key_invalid` on 401 — so a typo
  is caught at save time, not on first use. Omitting `key` keeps the stored one (lets the
  user change model without re-pasting).
- `ai_settings_clear` → deletes the keychain item.

`ai_run` replaces `requireAccount` + `account.RunAI` with `ai.Run`. `ai_preview` unchanged.

Deleted: `core/internal/account/` (all files and tests), `core/internal/api/account.go`,
the `account` field and constructor argument in `api.New`, the wiring in `main.go`.

### Desktop

- Delete `SignInDialog`, `AccountDialog`, `UpgradeDialog`, `AccountPanel` and the related
  state and functions in `+page.svelte` (`account`, `signIn*`, `upgrade*`, `plans`, polling).
- New `AiSettingsDialog.svelte`: provider select (OpenAI / OpenRouter), password-type key
  input (placeholder "Stored in your keychain", empty when a key exists), model text input
  prefilled with the provider default, Save, Remove key. Opened from where `AccountPanel`
  sat in the sidebar (a small "AI: OpenAI · gpt-4.1-mini" / "AI: not set up" row).
- `aiReady` becomes `!!session && aiSettings?.configured`. Attempting AI while unconfigured
  opens the dialog.
- `AskPanel`: sample-rows toggle no longer gated — always available, still off by default.
  `onupgrade` prop removed.
- `Problem.svelte`: drop upgrade/plan handling; add the four `ai_*` codes, with
  `ai_not_configured`/`ai_key_invalid`/`ai_model_unsupported` offering "Open AI settings".
- `Toolbar`, `Tour`, `mock.ts`, `rpc.ts`: remove account/plan types and copy; Tour step
  about signing in becomes "add your API key".
- `src-tauri/src/lib.rs`: stop forwarding `QUERYFLOW_CLOUD_URL` / `QUERYFLOW_SUPABASE_*`.
- CSP: unchanged — core makes the provider call, not the webview.

### Repo / CI / landing

- `.github/workflows/release-desktop.yml`: drop the Supabase `-ldflags -X`.
- `desktop/.env.staging` and any staging-credential docs: delete.
- Landing: delete `pages/billing/{success,cancel}.astro`; rewrite pricing/plan copy in
  `Ask.astro`, `Boundary.astro`, `Get.astro` to "free and open source, bring your own
  OpenAI or OpenRouter key".
- README / CONTRIBUTING / SECURITY: remove sign-in and cloud mentions; README documents
  key setup and that schema context goes to the chosen provider.
- CLAUDE.md: remove the cloud nested repo, RLS and "never move prompts into public" rules;
  record that prompts live in `core/internal/ai`.
- Vault: amend `phase 0 decisions.md` (new decision superseding accounts/billing ones),
  `core - code map.md`, `v2 migration plan.md`, start-here index.

### Left to the user (irreversible infrastructure)

Archive `queryflow-cloud`; stop and destroy the VPS; delete the Supabase project; remove
now-unused repo secrets/vars (`QUERYFLOW_SUPABASE_*`, `VPS_SSH_KEY` etc.); point or retire
any `api.` DNS record.

## Verification

- `cd core && go build ./... && go vet ./... && go test ./...`
- Unit tests in `core/internal/ai` using `httptest.Server` as the provider: success,
  refusal, truncation, 401 → `ai_key_invalid`, 429 quota vs rate limit, 400 json_schema →
  `ai_model_unsupported`, and an assertion that no error's `Details` contains the key.
  Negative control: break one mapping, confirm its test fails, restore.
- `ai_settings_*` round-trip test with `secrets.NewMemory()`.
- `grep -rniE "supabase|account|sign.?in|checkout|plan_id|cloud" core desktop/src` returns
  nothing unexpected.
- Desktop: `npm run check` and `npm run build`; then `tauri dev` with a real OpenAI key
  and a real OpenRouter key, run all three features; save a deliberately wrong key and see
  the save-time rejection.

## Calls made by Claude (check these)

- One keychain item for provider+model+key.
- Model is free text with a default, not a curated dropdown.
- Key validated at save via `GET /models`.
- Sample rows ungated (still opt-in per request).
- 60 s model timeout.
- Default model `gpt-4.1-mini` / `openai/gpt-4.1-mini`.

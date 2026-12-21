# QueryFlow Studio

A native desktop client for PostgreSQL. Browse schemas, run and edit queries,
filter and edit rows, export results. With your own OpenAI or OpenRouter key,
it can also explain queries, describe tables, and turn questions into SQL.

Your connection strings and query results stay on your machine. Saved
connections live in the OS keychain, and the app talks to your database
directly; there is no QueryFlow server in that path. Only the AI features call
out, straight to the provider you choose, and they send the schema context the
feature needs, never your rows unless you ask.

Download builds from [queryflow.emmanuelngoka.com](https://queryflow.emmanuelngoka.com) or the
[releases page](https://github.com/zillalikestocode/queryflow-releases/releases).

## How it fits together

```
desktop/   Tauri 2 shell + SvelteKit UI (static, no server)
core/      Go sidecar: database drivers, sessions, saved connections, history
landing/   queryflow.emmanuelngoka.com, an Astro static site
```

The Tauri shell starts `queryflow-core` as a sidecar process and talks to it
with JSON-RPC over stdin/stdout. Nothing listens on a network port.

## AI features

Ask, Explain and Describe call OpenAI or OpenRouter directly from `core`, using
an API key you provide. There is no QueryFlow account and no hosted service.

1. Open **Settings** from the bottom of the sidebar.
2. Pick a provider, paste your key, and optionally change the model (defaults:
   `gpt-4.1-mini` on OpenAI, `openai/gpt-4.1-mini` on OpenRouter).
3. Save. The key is checked with the provider, then stored in your OS keychain;
   it is never shown again or sent anywhere but the provider.

The features use structured (JSON-schema) output, so on OpenRouter pick a model
that supports it. The prompts live in `core/internal/ai/registry.go`.

Everything except the AI features works without a key.

## Building

You need Go (version in `core/go.mod`), Node 22 with pnpm, and a Rust
toolchain with [Tauri's prerequisites](https://v2.tauri.app/start/prerequisites/).

```bash
cd desktop
pnpm install
pnpm tauri:dev     # builds the Go sidecar, then starts the app
pnpm tauri:build   # release bundle for your platform
```

`pnpm tauri:dev` compiles `core/` into `desktop/src-tauri/binaries/` under the
name Tauri expects for your platform, so a change to the Go code needs a
restart of this command.

See [CONTRIBUTING.md](CONTRIBUTING.md) for tests and conventions.

## Security

Please report vulnerabilities privately; see [SECURITY.md](SECURITY.md).

## License and trademarks

The code is licensed under the [Apache License 2.0](LICENSE).

The license covers the code, not the name. "QueryFlow", "QueryFlow Studio" and
the QueryFlow logo identify the official builds. If you distribute a modified
version, give it a different name and icon, and point its updater somewhere
other than the official release feed, so that nobody mistakes it for an
official build. Using the name to describe compatibility ("works with
QueryFlow Studio") is fine.

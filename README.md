# QueryFlow Studio

A native desktop client for PostgreSQL. Browse schemas, run and edit queries,
filter and edit rows, export results. With an account, it can also explain
queries, profile data, and turn questions into SQL.

Your connection strings and query results stay on your machine. Saved
connections live in the OS keychain, and the app talks to your database
directly; there is no QueryFlow server in that path. Only the AI features call
out, to the QueryFlow cloud, and they send the schema context the feature
needs, never your rows unless you ask.

Download builds from [queryflow.studio](https://queryflow.studio) or the
[releases page](https://github.com/zillalikestocode/queryflow-releases/releases).

## How it fits together

```
desktop/   Tauri 2 shell + SvelteKit UI (static, no server)
core/      Go sidecar: database drivers, sessions, saved connections, history
landing/   queryflow.studio, an Astro static site
```

The Tauri shell starts `queryflow-core` as a sidecar process and talks to it
with JSON-RPC over stdin/stdout. Nothing listens on a network port, apart
from a loopback listener that lives for a few seconds during sign-in.

AI features go through the hosted QueryFlow cloud, which handles accounts,
plans and quota. That service is not part of this repository; the desktop
app reaches it at `https://api.queryflow.studio` unless `QUERYFLOW_CLOUD_URL`
is set. Everything except AI and sign-in works without an account.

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

Sign-in needs a Supabase project URL and anon key, supplied as
`QUERYFLOW_SUPABASE_URL` and `QUERYFLOW_SUPABASE_ANON_KEY`. Without them,
sign-in cannot complete; everything that does not need an account works
normally.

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

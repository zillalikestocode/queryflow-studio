# Contributing

Thanks for helping. Bug reports, fixes and small improvements are all welcome.
For anything larger than a bug fix, open an issue first so we can agree on the
approach before you spend time on it.

## Setup

See [Building](README.md#building) for the toolchain and how to run the app.

## Tests

Go code lives in the `core` module. Run commands from inside it; there is no
workspace file at the repository root.

```bash
cd core
go vet ./...
go test ./...
```

Tests that need a real PostgreSQL skip unless `TEST_DATABASE_URL` is set. Use a
throwaway database: the tests create and drop their own tables.

```bash
createdb queryflow_test
TEST_DATABASE_URL="postgres://localhost/queryflow_test?sslmode=disable" go test ./...
```

For the frontend:

```bash
cd desktop
pnpm check
```

CI runs all of the above on every pull request, with a Postgres container, so
a green PR means the database tests ran too.

## Conventions

- **Go:** `gofmt`, and errors wrapped with `%w`. Comments explain *why* a
  non-obvious choice was made, not what the code visibly does.
- **Errors reaching the UI** go through one envelope, `driver.Error{Code,
  Message, Details}`, with stable codes. The frontend interprets `code` in one
  place, so add a code rather than matching on message text.
- **Database engines** register by DSN scheme and declare what they support
  through a capability bitmask. An unsupported feature is a missing
  capability, never an empty result.
- **Commits:** one logical change each, with a message that says why.

## License

By contributing, you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE), the same as the rest of the project.

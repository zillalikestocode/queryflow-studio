package driver

import (
	"context"
	"testing"
)

type fake struct{ name string }

func (f fake) Name() string                             { return f.name }
func (fake) Capabilities() Capability                   { return CapTransactions }
func (fake) Open(context.Context, string) (Conn, error) { return nil, nil }
func (fake) Describe(string) (Target, error)            { return Target{}, nil }

func reset(t *testing.T) {
	t.Helper()

	mu.Lock()
	previous := registry
	registry = map[string]Driver{}
	mu.Unlock()

	t.Cleanup(func() {
		mu.Lock()
		registry = previous
		mu.Unlock()
	})
}

func TestSchemeLookup(t *testing.T) {
	reset(t)
	Register(fake{"pg"}, "postgres", "postgresql")

	for _, dsn := range []string{
		"postgres://localhost/app",
		"postgresql://user@host:5432/app?sslmode=require",
		"POSTGRES://localhost/app",
	} {
		if _, err := For(dsn); err != nil {
			t.Errorf("%s: %v", dsn, err)
		}
	}
}

func TestUnknownScheme(t *testing.T) {
	reset(t)
	Register(fake{"pg"}, "postgres")

	if _, err := For("mysql://localhost/app"); CodeOf(err) != CodeUnsupportedScheme {
		t.Fatalf("want %s, got %v", CodeUnsupportedScheme, err)
	}
}

func TestSchemelessGoesToTheOnlyEngine(t *testing.T) {
	reset(t)
	Register(fake{"pg"}, "postgres", "postgresql")

	// Valid Postgres key=value form. Both scheme aliases point at one driver,
	// so there is no ambiguity to resolve.
	got, err := For("host=localhost user=ada dbname=app sslmode=disable")
	if err != nil {
		t.Fatalf("key=value dsn should resolve: %v", err)
	}
	if got.Name() != "pg" {
		t.Fatalf("want the sole engine, got %q", got.Name())
	}
}

func TestSchemelessIsAmbiguousWithTwoEngines(t *testing.T) {
	reset(t)
	Register(fake{"pg"}, "postgres")
	Register(fake{"my"}, "mysql")

	_, err := For("host=localhost user=ada dbname=app")
	if CodeOf(err) != CodeInvalidDSN {
		t.Fatalf("want %s once more than one engine exists, got %v", CodeInvalidDSN, err)
	}
}

func TestGarbageIsStillRejected(t *testing.T) {
	reset(t)
	Register(fake{"pg"}, "postgres")

	// No scheme and no key=value pairs — nothing to route on.
	if _, err := For("not-a-dsn"); CodeOf(err) != CodeInvalidDSN {
		t.Fatalf("want %s, got %v", CodeInvalidDSN, err)
	}
}

func TestCapabilityNames(t *testing.T) {
	set := CapForeignKeys | CapExplainAnalyze

	if !set.Has(CapForeignKeys) || set.Has(CapDDL) {
		t.Fatal("Has should test membership")
	}
	if names := set.Names(); len(names) != 2 {
		t.Fatalf("want 2 names, got %v", names)
	}
}

func TestTargetString(t *testing.T) {
	cases := map[string]Target{
		"ada@localhost:5432/app": {User: "ada", Host: "localhost", Port: 5432, Database: "app"},
		"localhost/app":          {Host: "localhost", Database: "app"},
		"localhost:5432":         {Host: "localhost", Port: 5432},
	}
	for want, target := range cases {
		if got := target.String(); got != want {
			t.Errorf("want %q, got %q", want, got)
		}
	}
}

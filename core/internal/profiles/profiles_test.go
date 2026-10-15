package profiles

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func newStore(t *testing.T) *Store {
	t.Helper()

	store, err := Open(filepath.Join(t.TempDir(), "connections.json"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return store
}

var localhost = driver.Target{User: "ada", Host: "localhost", Port: 5432, Database: "commerce"}

func TestListIsEmptyBeforeAnythingIsSaved(t *testing.T) {
	got, err := newStore(t).List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("want no profiles, got %d", len(got))
	}
}

func TestAddThenGet(t *testing.T) {
	store := newStore(t)

	added, err := store.Add("Local", "postgresql", localhost)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if added.ID == "" {
		t.Fatal("want an id")
	}

	got, err := store.Get(added.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Local" || got.Target.Database != "commerce" {
		t.Fatalf("round trip lost data: %+v", got)
	}
}

func TestNameDefaultsToTheTarget(t *testing.T) {
	added, err := newStore(t).Add("   ", "postgresql", localhost)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if added.Name != "ada@localhost:5432/commerce" {
		t.Fatalf("want the target as the label, got %q", added.Name)
	}
}

func TestPersistsAcrossStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connections.json")

	first, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := first.Add("Local", "postgresql", localhost); err != nil {
		t.Fatalf("add: %v", err)
	}

	second, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := second.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Local" {
		t.Fatalf("want the profile to survive a reopen, got %+v", got)
	}
}

func TestFileNeverHoldsASecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connections.json")

	store, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := store.Add("Local", "postgresql", localhost); err != nil {
		t.Fatalf("add: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	// The store is handed a parsed Target, never a DSN, so a password has no
	// path into this file. Asserting it anyway documents the intent.
	for _, forbidden := range []string{"password", "postgres://", "sslmode"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("saved connections file contains %q: %s", forbidden, raw)
		}
	}

	var decoded []Profile
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("file should be valid json: %v", err)
	}
}

func TestFileIsNotWorldReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connections.json")

	store, _ := Open(path)
	if _, err := store.Add("Local", "postgresql", localhost); err != nil {
		t.Fatalf("add: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("want 0600, got %o", perm)
	}
}

func TestRenameAndTouch(t *testing.T) {
	store := newStore(t)

	added, _ := store.Add("Local", "postgresql", localhost)
	if added.LastUsedAt != nil {
		t.Error("a new profile has never been used")
	}

	if err := store.Rename(added.ID, "Production"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if err := store.Touch(added.ID); err != nil {
		t.Fatalf("touch: %v", err)
	}

	got, _ := store.Get(added.ID)
	if got.Name != "Production" {
		t.Errorf("want the new name, got %q", got.Name)
	}
	if got.LastUsedAt == nil {
		t.Error("want a last-used timestamp")
	}
}

func TestRenameIgnoresBlankNames(t *testing.T) {
	store := newStore(t)
	added, _ := store.Add("Local", "postgresql", localhost)

	if err := store.Rename(added.ID, "  "); err != nil {
		t.Fatalf("rename: %v", err)
	}

	got, _ := store.Get(added.ID)
	if got.Name != "Local" {
		t.Fatalf("a blank name must not erase the label, got %q", got.Name)
	}
}

func TestDelete(t *testing.T) {
	store := newStore(t)
	added, _ := store.Add("Local", "postgresql", localhost)

	if err := store.Delete(added.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.Get(added.ID); driver.CodeOf(err) != driver.CodeNotFound {
		t.Fatalf("want %s, got %v", driver.CodeNotFound, err)
	}
	if err := store.Delete(added.ID); driver.CodeOf(err) != driver.CodeNotFound {
		t.Fatalf("deleting twice should report %s, got %v", driver.CodeNotFound, err)
	}
}

func TestUnknownIDsReportNotFound(t *testing.T) {
	store := newStore(t)

	for name, err := range map[string]error{
		"get":    func() error { _, e := store.Get("nope"); return e }(),
		"rename": store.Rename("nope", "x"),
		"touch":  store.Touch("nope"),
		"delete": store.Delete("nope"),
	} {
		if driver.CodeOf(err) != driver.CodeNotFound {
			t.Errorf("%s: want %s, got %v", name, driver.CodeNotFound, err)
		}
	}
}

func TestListIsSortedByName(t *testing.T) {
	store := newStore(t)

	for _, name := range []string{"zeta", "Alpha", "middle"} {
		if _, err := store.Add(name, "postgresql", localhost); err != nil {
			t.Fatalf("add %s: %v", name, err)
		}
	}

	got, _ := store.List()
	want := []string{"Alpha", "middle", "zeta"}
	for i, profile := range got {
		if profile.Name != want[i] {
			t.Fatalf("want %v, got %q at %d", want, profile.Name, i)
		}
	}
}

func TestCorruptFileReportsClearly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connections.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	store, _ := Open(path)
	if _, err := store.List(); err == nil {
		t.Fatal("want an error for an unreadable file")
	}
}

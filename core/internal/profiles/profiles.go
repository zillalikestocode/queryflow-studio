package profiles

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

type Profile struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	DriverName string        `json:"driverName"`
	Target     driver.Target `json:"target"`
	CreatedAt  time.Time     `json:"createdAt"`
	LastUsedAt *time.Time    `json:"lastUsedAt,omitempty"`
}

type Store struct {
	mu   sync.Mutex
	path string
}

func Open(path string) (*Store, error) {
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, driver.Wrap(driver.CodeInternal, err, "could not locate the configuration directory")
		}
		path = filepath.Join(dir, "QueryFlow", "connections.json")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "could not create the configuration directory")
	}

	return &Store{path: path}, nil
}

func (s *Store) List() ([]Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.read()
}

func (s *Store) Get(id string) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	saved, err := s.read()
	if err != nil {
		return Profile{}, err
	}

	for _, profile := range saved {
		if profile.ID == id {
			return profile, nil
		}
	}
	return Profile{}, driver.Errf(driver.CodeNotFound, "no saved connection with id %q", id)
}

func (s *Store) Add(name, driverName string, target driver.Target) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	saved, err := s.read()
	if err != nil {
		return Profile{}, err
	}

	label := strings.TrimSpace(name)
	if label == "" {
		label = target.String()
	}

	profile := Profile{
		ID:         rand.Text(),
		Name:       label,
		DriverName: driverName,
		Target:     target,
		CreatedAt:  time.Now(),
	}

	saved = append(saved, profile)

	if err := s.write(saved); err != nil {
		return Profile{}, err
	}
	return profile, nil
}

func (s *Store) Rename(id, name string) error {
	return s.update(id, func(p *Profile) {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			p.Name = trimmed
		}
	})
}

func (s *Store) Touch(id string) error {
	now := time.Now()
	return s.update(id, func(p *Profile) { p.LastUsedAt = &now })
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	saved, err := s.read()
	if err != nil {
		return err
	}

	kept := slices.DeleteFunc(saved, func(p Profile) bool { return p.ID == id })
	if len(kept) == len(saved) {
		return driver.Errf(driver.CodeNotFound, "no saved connection with id %q", id)
	}

	return s.write(kept)
}

func (s *Store) update(id string, apply func(*Profile)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	saved, err := s.read()
	if err != nil {
		return err
	}

	for i := range saved {
		if saved[i].ID == id {
			apply(&saved[i])
			return s.write(saved)
		}
	}
	return driver.Errf(driver.CodeNotFound, "no saved connection with id %q", id)
}

func (s *Store) read() ([]Profile, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []Profile{}, nil
		}
		return nil, driver.Wrap(driver.CodeInternal, err, "could not read saved connections")
	}

	saved := []Profile{}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, driver.Wrap(driver.CodeInternal, err, "saved connections file is not readable")
	}

	slices.SortFunc(saved, func(a, b Profile) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return saved, nil
}

func (s *Store) write(saved []Profile) error {
	raw, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not encode saved connections")
	}

	temp := s.path + ".tmp"

	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not write saved connections")
	}
	if err := os.Rename(temp, s.path); err != nil {
		_ = os.Remove(temp)
		return driver.Wrap(driver.CodeInternal, err, "could not replace saved connections")
	}

	return nil
}

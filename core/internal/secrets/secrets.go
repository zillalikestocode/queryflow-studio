package secrets

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const service = "QueryFlow"

type Store interface {
	Set(id, secret string) error
	Get(id string) (string, error)
	Delete(id string) error
}

type Keychain struct{}

func NewKeychain() Keychain { return Keychain{} }

func (Keychain) Set(id, secret string) error {
	if err := keyring.Set(service, id, secret); err != nil {
		return driver.Wrap(driver.CodeInternal, err, "could not save the connection string to the keychain")
	}
	return nil
}

func (Keychain) Get(id string) (string, error) {
	secret, err := keyring.Get(service, id)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", driver.Errf(driver.CodeNotFound, "no saved connection string for %q", id)
		}
		return "", driver.Wrap(driver.CodeInternal, err, "could not read the connection string from the keychain")
	}
	return secret, nil
}

func (Keychain) Delete(id string) error {
	if err := keyring.Delete(service, id); err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return driver.Wrap(driver.CodeInternal, err, "could not remove the connection string from the keychain")
	}
	return nil
}

type Memory struct {
	mu      sync.Mutex
	secrets map[string]string
}

func NewMemory() *Memory {
	return &Memory{secrets: make(map[string]string)}
}

func (m *Memory) Set(id, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secrets[id] = secret
	return nil
}

func (m *Memory) Get(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	secret, ok := m.secrets[id]
	if !ok {
		return "", driver.Errf(driver.CodeNotFound, "no saved connection string for %q", id)
	}
	return secret, nil
}

func (m *Memory) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.secrets, id)
	return nil
}

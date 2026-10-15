package session

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

func NewManager() *Manager {
	return &Manager{
		sessions: make(map[string]*Session),
	}
}

type OpenParams struct {
	DSN  string
	Name string
}

type Session struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Capabilities []string  `json:"capabilities"`
	DriverName   string    `json:"driverName"`
	OpenedAt     time.Time `json:"openedAt"`

	conn driver.Conn
	dsn  string

	pinMu  sync.Mutex
	pinned driver.Pinned
}

func (s *Session) Conn() driver.Conn {
	return s.conn
}

// Execute runs a statement on this session's pinned connection so that
// session state — temp tables, SET, hand-driven transactions — survives
// between calls. Introspection deliberately does not use this path, so a
// long query cannot block the schema sidebar.
func (s *Session) Execute(ctx context.Context, stmt driver.Statement) (*domain.ResultSet, error) {
	held, err := s.pin(ctx)
	if err != nil {
		return nil, err
	}
	if held == nil {
		return s.conn.Execute(ctx, stmt)
	}

	return held.Execute(ctx, stmt)
}

func (s *Session) pin(ctx context.Context) (driver.Pinned, error) {
	pinner, ok := s.conn.(driver.Pinner)
	if !ok {
		return nil, nil
	}

	s.pinMu.Lock()
	defer s.pinMu.Unlock()

	if s.pinned != nil {
		if s.pinned.Healthy() {
			return s.pinned, nil
		}
		s.pinned.Release()
		s.pinned = nil
	}

	held, err := pinner.Pin(ctx)
	if err != nil {
		return nil, err
	}

	s.pinned = held
	return held, nil
}

// TxState is TxNone for a driver that cannot pin a connection, since without
// one no transaction can outlive a single call.
func (s *Session) TxState() driver.TxState {
	s.pinMu.Lock()
	defer s.pinMu.Unlock()

	if s.pinned == nil {
		return driver.TxNone
	}
	return s.pinned.TxState()
}

func (s *Session) releasePin() {
	s.pinMu.Lock()
	defer s.pinMu.Unlock()

	if s.pinned != nil {
		s.pinned.Release()
		s.pinned = nil
	}
}

func (m *Manager) Open(ctx context.Context, params OpenParams) (*Session, error) {
	d, err := driver.For(params.DSN)
	if err != nil {
		return nil, err
	}

	conn, err := d.Open(ctx, params.DSN)
	if err != nil {
		return nil, err
	}

	session := &Session{
		ID:           rand.Text(),
		Name:         params.Name,
		Capabilities: d.Capabilities().Names(),
		DriverName:   d.Name(),
		OpenedAt:     time.Now(),
		conn:         conn,
		dsn:          params.DSN,
	}

	m.mu.Lock()
	m.sessions[session.ID] = session
	m.mu.Unlock()

	return session, nil
}

func (m *Manager) Get(id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	session, ok := m.sessions[id]
	if !ok {
		return nil, driver.Errf(driver.CodeNotConnected, "no connection with id %q", id)
	}

	return session, nil
}

func (m *Manager) Close(id string) error {
	m.mu.Lock()
	session, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()

	if !ok {
		return driver.Errf(driver.CodeNotConnected, "no connection with id %q", id)
	}

	session.releasePin()

	return session.conn.Close()
}

func (m *Manager) CloseAll() error {
	m.mu.Lock()
	closing := m.sessions
	m.sessions = make(map[string]*Session)
	m.mu.Unlock()

	var errs []error
	for _, session := range closing {
		session.releasePin()

		if err := session.conn.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (m *Manager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]*Session, 0, len(m.sessions))
	for _, session := range m.sessions {
		out = append(out, session)
	}

	slices.SortFunc(out, func(a, b *Session) int {
		if c := a.OpenedAt.Compare(b.OpenedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})

	return out
}

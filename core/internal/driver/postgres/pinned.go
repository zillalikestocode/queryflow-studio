package postgres

import (
	"context"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zillalikestocode/queryflow-studio/core/internal/domain"
	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

var (
	_ driver.Pinner = (*Conn)(nil)
	_ driver.Pinned = (*pinnedConn)(nil)
)

func (c *Conn) Pin(ctx context.Context) (driver.Pinned, error) {
	if c.closed.Load() {
		return nil, driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}

	held, err := c.pool.Acquire(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	return &pinnedConn{
		conn: held,
		slot: make(chan struct{}, 1),
	}, nil
}

type pinnedConn struct {
	conn     *pgxpool.Conn
	slot     chan struct{}
	released atomic.Bool
	broken   atomic.Bool
	// Snapshot of the server's transaction status taken while the slot is
	// held, so TxState never races an in-flight statement.
	tx atomic.Value
}

func (p *pinnedConn) Execute(ctx context.Context, stmt driver.Statement) (*domain.ResultSet, error) {
	if p.released.Load() {
		return nil, driver.Errf(driver.CodeNotConnected, "the session is closed")
	}

	select {
	case p.slot <- struct{}{}:
		defer func() { <-p.slot }()
	case <-ctx.Done():
		return nil, mapError(ctx.Err())
	}

	if p.released.Load() {
		return nil, driver.Errf(driver.CodeNotConnected, "the session is closed")
	}

	result, err := executeOn(ctx, p.conn, stmt)
	if err != nil {
		switch driver.CodeOf(err) {
		case driver.CodeNotConnected, driver.CodeConnectFailed:
			p.broken.Store(true)
		}
	}
	p.tx.Store(txStateOf(p.conn))

	return result, err
}

func (p *pinnedConn) TxState() driver.TxState {
	if state, ok := p.tx.Load().(driver.TxState); ok && p.Healthy() {
		return state
	}
	return driver.TxNone
}

// txStateOf maps the ReadyForQuery status byte the server sends after every
// statement: 'I' idle, 'T' in a transaction, 'E' in a failed transaction.
func txStateOf(conn *pgxpool.Conn) driver.TxState {
	switch conn.Conn().PgConn().TxStatus() {
	case 'T':
		return driver.TxOpen
	case 'E':
		return driver.TxFailed
	default:
		return driver.TxNone
	}
}

func (p *pinnedConn) Healthy() bool {
	return !p.released.Load() && !p.broken.Load()
}

func (p *pinnedConn) Release() {
	if p.released.Swap(true) {
		return
	}
	p.conn.Release()
}

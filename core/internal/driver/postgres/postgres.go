package postgres

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

const (
	defaultMaxConns          = 6
	defaultMinConns          = 0
	defaultMaxConnLifetime   = time.Hour
	defaultMaxConnIdleTime   = 5 * time.Minute
	defaultHealthCheckPeriod = time.Minute
	defaultConnectTimeout    = 10 * time.Second
	defaultStatementTimeout  = "30000"
	applicationName          = "queryflow"
)

var (
	_ driver.Driver = Driver{}
	_ driver.Conn   = (*Conn)(nil)
)

type Driver struct{}

func New() Driver { return Driver{} }

func (Driver) Name() string { return "postgresql" }

func (Driver) Capabilities() driver.Capability {
	return driver.CapForeignKeys |
		driver.CapExplainAnalyze |
		driver.CapTransactions |
		driver.CapSchemas |
		driver.CapReadOnlyTx |
		driver.CapDDL |
		driver.CapRowComments
}

func (Driver) Open(ctx context.Context, dsn string) (driver.Conn, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, driver.Wrap(driver.CodeInvalidDSN, err, "could not parse the connection string")
	}

	applyPoolDefaults(cfg)

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, driver.Wrap(driver.CodeConnectFailed, err, "could not create the connection pool")
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, driver.Wrap(driver.CodeConnectFailed, err, "could not reach the database")
	}

	return &Conn{pool: pool}, nil
}

func applyPoolDefaults(cfg *pgxpool.Config) {
	cfg.MaxConns = defaultMaxConns
	cfg.MinConns = defaultMinConns
	cfg.MaxConnLifetime = defaultMaxConnLifetime
	cfg.MaxConnIdleTime = defaultMaxConnIdleTime
	cfg.HealthCheckPeriod = defaultHealthCheckPeriod
	cfg.ConnConfig.ConnectTimeout = defaultConnectTimeout

	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = defaultStatementTimeout
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["application_name"]; !ok {
		cfg.ConnConfig.RuntimeParams["application_name"] = applicationName
	}
}

type Conn struct {
	pool   *pgxpool.Pool
	closed atomic.Bool
}

func (c *Conn) Ping(ctx context.Context) error {
	if c.closed.Load() {
		return driver.Errf(driver.CodeNotConnected, "the connection is closed")
	}
	if err := c.pool.Ping(ctx); err != nil {
		return driver.Wrap(driver.CodeConnectFailed, err, "the database is not reachable")
	}
	return nil
}

func (c *Conn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.pool.Close()
	return nil
}

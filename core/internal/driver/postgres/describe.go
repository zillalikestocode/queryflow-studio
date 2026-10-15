package postgres

import (
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func (Driver) Describe(dsn string) (driver.Target, error) {
	cfg, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return driver.Target{}, driver.Wrap(driver.CodeInvalidDSN, err, "could not parse the connection string")
	}

	return driver.Target{
		User:     cfg.User,
		Host:     cfg.Host,
		Port:     cfg.Port,
		Database: cfg.Database,
	}, nil
}

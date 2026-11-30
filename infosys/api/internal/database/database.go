package database

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NormalizeDSN converts the SQLAlchemy-style URL used by the Python backend
// into one pgx understands.
func NormalizeDSN(dsn string) string {
	dsn = strings.Replace(dsn, "postgresql+psycopg2://", "postgres://", 1)
	dsn = strings.Replace(dsn, "postgresql+asyncpg://", "postgres://", 1)
	dsn = strings.Replace(dsn, "postgresql://", "postgres://", 1)
	return dsn
}

// NewPool creates a lazy connection pool; pgxpool does not dial until the
// first query, matching the Python engine's behaviour.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(NormalizeDSN(dsn))
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 20
	cfg.MinConns = 4
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = time.Minute
	return pgxpool.NewWithConfig(ctx, cfg)
}

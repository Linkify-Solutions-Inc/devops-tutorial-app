// Package storage holds the connections to Postgres and Redis, plus the tiny
// embedded migration runner.
package storage

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPostgres opens a pooled connection to Postgres and verifies it with a ping
// before returning, so a bad DATABASE_URL fails fast at startup.
func NewPostgres(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

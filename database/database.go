package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	parseUrl, parseErr := pgxpool.ParseConfig(url)
	if parseErr != nil {
		return nil, fmt.Errorf("Error parsing DB url: %w", parseErr)
	}

	parseUrl.MaxConns = 20

	pool, err := pgxpool.NewWithConfig(ctx, parseUrl)

	if err != nil {
		return nil, fmt.Errorf("Error creating pool: %w", err)
	}
	return pool, nil
}

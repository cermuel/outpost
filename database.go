package main

import (
	"context"
	"time"

	"github.com/cermuel/outpost/config"
	"github.com/cermuel/outpost/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewDatabase(env config.Config) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*20)
	defer cancel()

	pool, poolErr := database.Connect(ctx, env.Database.URL)

	if poolErr != nil {
		return nil, poolErr
	}

	return pool, nil
}

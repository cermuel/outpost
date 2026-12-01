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
	migrateCtx, migrateCancel := context.WithTimeout(context.Background(), time.Second*20)
	defer migrateCancel()

	pool, poolErr := database.Connect(ctx, env.Database.URL)

	if poolErr != nil {
		return nil, poolErr
	}

	migrateErr := database.Migrate(migrateCtx, pool)

	if migrateErr != nil {
		return nil, migrateErr
	}

	riverMigrateErr := database.MigrateRiver(migrateCtx, pool)

	if riverMigrateErr != nil {
		return nil, riverMigrateErr
	}

	return pool, nil
}

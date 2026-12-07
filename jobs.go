package main

import (
	"context"
	"log"
	"time"

	"github.com/cermuel/outpost/jobs"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

func NewJobClient(pool *pgxpool.Pool, mail *mail.ResendMailer, runRepo *repositories.WorkflowRunRepository) (*river.Client[pgx.Tx], error) {
	client, err := jobs.NewClient(pool, mail, runRepo)

	if err != nil {
		return nil, err
	}

	startErr := client.Start(context.Background())

	if startErr != nil {
		return nil, startErr
	}

	return client, nil
}

func StopJobClient(client *river.Client[pgx.Tx]) {
	stopCtx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()

	stopErr := client.Stop(stopCtx)

	if stopErr != nil {
		log.Printf("Error stopping job client: %s", stopErr)
	}

}

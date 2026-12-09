package jobs

import (
	"fmt"

	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

func NewClient(pool *pgxpool.Pool, mailClient *mail.ResendMailer, runRepo *repositories.WorkflowRunRepository) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &SendResetMailWorker{resend: mailClient})
	river.AddWorker(workers, &SendWorkspaceInviteWorker{resend: mailClient})
	river.AddWorker(workers, &SendOTPMailWorker{resend: mailClient})
	river.AddWorker(workers, &StartWorkflowRunWorker{pool: pool})
	river.AddWorker(workers, &AdvanceWorkflowRunWorker{pool: pool, resend: mailClient, runRepo: runRepo})
	river.AddWorker(workers, &ExportResponsesWorker{
		formRepo:     repositories.NewFormRepository(pool),
		responseRepo: repositories.NewResponseRepository(pool),
		resend:       mailClient,
	})

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:   map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 5}},
		Workers:  workers,
		PollOnly: true,
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return client, nil
}

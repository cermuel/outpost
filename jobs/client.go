package jobs

import (
	"fmt"

	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/robfig/cron/v3"
	"github.com/zishang520/socket.io/servers/socket/v3"
)

func getCronTimes() (nightly cron.Schedule, test cron.Schedule) {
	nightly, err := cron.ParseStandard("CRON_TZ=Africa/Lagos 0 2 * * *")
	if err != nil {
		panic(err)
	}
	test, err = cron.ParseStandard("CRON_TZ=Africa/Lagos 02 15 * * *")
	if err != nil {
		panic(err)
	}
	return nightly, test
}

func getDigestTime() cron.Schedule {
	morning, err := cron.ParseStandard("CRON_TZ=Africa/Lagos 0 8 * * *")
	if err != nil {
		panic(err)
	}
	return morning
}

func NewClient(pool *pgxpool.Pool, mailClient *mail.ResendMailer, redisClient *redis.Client, runRepo *repositories.WorkflowRunRepository, frontendUrl string, io *socket.Server) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &SendResetMailWorker{resend: mailClient})
	river.AddWorker(workers, &SendWorkspaceInviteWorker{resend: mailClient})
	river.AddWorker(workers, &SendOTPMailWorker{resend: mailClient})
	river.AddWorker(workers, &StartWorkflowRunWorker{pool: pool})
	river.AddWorker(workers, &ClearResponseWorker{pool: pool})
	river.AddWorker(workers, &AdvanceWorkflowRunWorker{pool: pool, resend: mailClient, runRepo: runRepo})
	river.AddWorker(workers, &ExportResponsesWorker{
		formRepo:     repositories.NewFormRepository(pool, redisClient),
		responseRepo: repositories.NewResponseRepository(pool),
		resend:       mailClient,
	})

	notificationRepo := repositories.NewNotificationRepository(pool)
	river.AddWorker(workers, &SendNotificationWorker{notificationRepo: notificationRepo, io: io})
	river.AddWorker(workers, &SendNotificationMailWorker{notificationRepo: notificationRepo, resend: mailClient, frontendUrl: frontendUrl})
	river.AddWorker(workers, &QueueDigestsWorker{notificationRepo: notificationRepo})
	river.AddWorker(workers, &SendDigestWorker{notificationRepo: notificationRepo, resend: mailClient, frontendUrl: frontendUrl})

	nightly, _ := getCronTimes()
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 5},
			notificationQueue:  {MaxWorkers: 2},
		},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(nightly, func() (river.JobArgs, *river.InsertOpts) {
				return ClearResponseArgs{}, nil
			}, nil),
			river.NewPeriodicJob(getDigestTime(), func() (river.JobArgs, *river.InsertOpts) {
				return QueueDigestsArgs{}, nil
			}, nil),
		},
		PollOnly: true,
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return client, nil
}

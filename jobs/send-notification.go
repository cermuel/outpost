package jobs

import (
	"context"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/realtime"
	"github.com/cermuel/outpost/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/zishang520/socket.io/servers/socket/v3"
)

// notificationQueue keeps notification mails from holding up OTP and reset mails.
const notificationQueue = "notifications"

type SendNotificationArgs struct {
	dto.NotificationPayload
}

func (SendNotificationArgs) Kind() string {
	return "send-notification"
}

func (SendNotificationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5}
}

type SendNotificationWorker struct {
	river.WorkerDefaults[SendNotificationArgs]
	notificationRepo *repositories.NotificationRepository
	io               *socket.Server
}

func (w *SendNotificationWorker) Work(ctx context.Context, job *river.Job[SendNotificationArgs]) error {
	client := river.ClientFromContext[pgx.Tx](ctx)

	notifications, err := w.notificationRepo.Send(ctx, job.Args.NotificationPayload, func(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
		mails := make([]river.InsertManyParams, 0, len(ids))
		for _, id := range ids {
			mails = append(mails, river.InsertManyParams{Args: SendNotificationMailArgs{NotificationID: id}})
		}
		_, err := client.InsertManyTx(ctx, tx, mails)
		return err
	})
	if err != nil {
		return err
	}

	realtime.EmitNotifications(w.io, notifications)
	return nil
}

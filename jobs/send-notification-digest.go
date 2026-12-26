package jobs

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

const maxDigestItems = 20

// QueueDigestsArgs runs daily and queues one digest per user and workspace.
type QueueDigestsArgs struct{}

func (QueueDigestsArgs) Kind() string {
	return "queue-notification-digests"
}

func (QueueDigestsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Hour},
	}
}

type QueueDigestsWorker struct {
	river.WorkerDefaults[QueueDigestsArgs]
	notificationRepo *repositories.NotificationRepository
}

func (w *QueueDigestsWorker) Work(ctx context.Context, job *river.Job[QueueDigestsArgs]) error {
	recipients, err := w.notificationRepo.DigestRecipients(ctx)
	if err != nil {
		return err
	}
	if len(recipients) == 0 {
		return nil
	}

	digests := make([]river.InsertManyParams, 0, len(recipients))
	for _, to := range recipients {
		digests = append(digests, river.InsertManyParams{Args: SendDigestArgs{UserID: to.UserID, WorkspaceID: to.WorkspaceID}})
	}
	if _, err := river.ClientFromContext[pgx.Tx](ctx).InsertMany(ctx, digests); err != nil {
		return fmt.Errorf("Error queueing notification digests: %w", err)
	}
	return nil
}

type SendDigestArgs struct {
	UserID      uuid.UUID `json:"user_id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
}

func (SendDigestArgs) Kind() string {
	return "send-notification-digest"
}

func (SendDigestArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 5,
		Queue:       notificationQueue,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByPeriod: time.Hour},
	}
}

type SendDigestWorker struct {
	river.WorkerDefaults[SendDigestArgs]
	notificationRepo *repositories.NotificationRepository
	resend           *mail.ResendMailer
	frontendUrl      string
}

func (w *SendDigestWorker) Work(ctx context.Context, job *river.Job[SendDigestArgs]) error {
	to := dto.DigestRecipient{UserID: job.Args.UserID, WorkspaceID: job.Args.WorkspaceID}
	// A fixed cutoff keeps the content the same when the job is retried.
	before := job.CreatedAt

	digest, err := w.notificationRepo.Digest(ctx, to, before)
	if err != nil {
		return err
	}
	if len(digest.Items) == 0 {
		return nil
	}

	shown := digest.Items[:min(len(digest.Items), maxDigestItems)]
	items := make([]mail.DigestMailItem, 0, len(shown))
	for _, item := range shown {
		items = append(items, mail.DigestMailItem{Title: item.Title, Count: item.Count, URL: frontendLink(w.frontendUrl, item.Link)})
	}

	html, err := mail.RenderDigest(mail.DigestMailData{
		WorkspaceName: digest.WorkspaceName,
		Items:         items,
		More:          len(digest.Items) - len(shown),
		URL:           w.frontendUrl,
	})
	if err != nil {
		return fmt.Errorf("Error rendering notification digest: %w", err)
	}

	err = w.resend.Send(ctx, mail.Email{
		To:             digest.Email,
		Subject:        "Your daily summary for " + digest.WorkspaceName,
		HTML:           html,
		IdempotencyKey: fmt.Sprintf("notification-digest-%d", job.ID),
	})
	if err != nil {
		return fmt.Errorf("Error sending notification digest: %w", err)
	}

	return w.notificationRepo.MarkDigested(ctx, to, before)
}

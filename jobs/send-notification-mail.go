package jobs

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/riverqueue/river"
)

type SendNotificationMailArgs struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

func (SendNotificationMailArgs) Kind() string {
	return "send-notification-mail"
}

func (SendNotificationMailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, Queue: notificationQueue}
}

type SendNotificationMailWorker struct {
	river.WorkerDefaults[SendNotificationMailArgs]
	notificationRepo *repositories.NotificationRepository
	resend           *mail.ResendMailer
	frontendUrl      string
}

func (w *SendNotificationMailWorker) Work(ctx context.Context, job *river.Job[SendNotificationMailArgs]) error {
	n, err := w.notificationRepo.FindMail(ctx, job.Args.NotificationID)
	if errors.Is(err, codes.ErrNotificationNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if n.EmailedAt != nil {
		return nil
	}

	// The user may have turned this off while the mail was queued.
	frequency, err := w.notificationRepo.Check(ctx, dto.CheckNotiPayload{
		UserID:      n.UserID,
		WorkspaceID: n.WorkspaceID,
		FormID:      n.FormID,
		Event:       n.Event,
		Channel:     model.Email,
	})
	if err != nil {
		return err
	}
	if frequency == model.Off {
		return nil
	}

	html, err := mail.RenderNotification(mail.NotificationMailData{
		Title:         n.Title,
		Body:          n.Body,
		URL:           frontendLink(w.frontendUrl, n.Link),
		WorkspaceName: n.WorkspaceName,
	})
	if err != nil {
		return fmt.Errorf("Error rendering notification mail: %w", err)
	}

	err = w.resend.Send(ctx, mail.Email{
		To:             n.Email,
		Subject:        n.Title,
		HTML:           html,
		IdempotencyKey: "notification-" + job.Args.NotificationID.String(),
	})
	if err != nil {
		return fmt.Errorf("Error sending notification mail: %w", err)
	}

	return w.notificationRepo.MarkEmailed(ctx, job.Args.NotificationID)
}

func frontendLink(frontendUrl string, path *string) string {
	if path == nil {
		return frontendUrl
	}
	return frontendUrl + *path
}

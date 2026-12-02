package jobs

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/cermuel/outpost/mail"
	"github.com/riverqueue/river"
)

type SendWorkspaceInviteMailArgs struct {
	Email         string `json:"email"`
	Url           string `json:"url"`
	WorkspaceName string `json:"workspace_name"`
	InviterName   string `json:"inviter_name"`
}

func (SendWorkspaceInviteMailArgs) Kind() string {
	return "send-workspace-invite-mail"
}

func (SendWorkspaceInviteMailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Minute * 1, ByArgs: true},
	}
}

type SendWorkspaceInviteWorker struct {
	river.WorkerDefaults[SendWorkspaceInviteMailArgs]
	resend *mail.ResendMailer
}

func (w *SendWorkspaceInviteWorker) Work(ctx context.Context, job *river.Job[SendWorkspaceInviteMailArgs]) error {
	html, htmlErr := mail.RenderWorkspaceInvite(mail.WorkspaceInviteData{
		ExpiresIn:     "7 days",
		WorkspaceName: job.Args.WorkspaceName,
		Email:         strings.ToLower(job.Args.Email),
		InviteURL:     job.Args.Url,
		InviterName:   job.Args.InviterName,
		Year:          time.Now().Year(),
	})

	if htmlErr != nil {
		log.Printf("Error creating html for workspace invite: %s", htmlErr)
		return htmlErr
	}

	err := w.resend.Send(ctx, mail.Email{
		To:      job.Args.Email,
		Subject: "You have been invited",
		HTML:    html,
	})

	if err != nil {
		log.Printf("Error sending resend email for worskapce invite: %s", err)
		return err
	}

	return nil

}

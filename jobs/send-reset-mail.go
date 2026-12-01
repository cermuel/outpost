package jobs

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/cermuel/outpost/mail"
	"github.com/riverqueue/river"
)

type SendResetMailArgs struct {
	Email string `json:"email"`
	Url   string `json:"url"`
}

func (SendResetMailArgs) Kind() string {
	return "send-reset-mail"
}

func (SendResetMailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Minute * 1, ByArgs: true},
	}
}

type SendResetMailWorker struct {
	river.WorkerDefaults[SendResetMailArgs]
	resend *mail.ResendMailer
}

func (w *SendResetMailWorker) Work(ctx context.Context, job *river.Job[SendResetMailArgs]) error {
	html, htmlErr := mail.RenderResetPassword(mail.ResetPasswordData{
		ExpiresIn: "10 minutes",
		Email:     strings.ToLower(job.Args.Email),
		ResetURL:  job.Args.Url,
		Year:      time.Now().Year(),
	})

	if htmlErr != nil {
		log.Printf("Error creating html for reset password: %s", htmlErr)
		return htmlErr
	}

	err := w.resend.Send(ctx, mail.Email{
		To:      job.Args.Email,
		Subject: "Reset your password",
		HTML:    html,
	})

	if err != nil {
		log.Printf("Error sending resend email for reset password: %s", err)
		return err
	}

	return nil

}

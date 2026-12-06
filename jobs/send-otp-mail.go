package jobs

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/cermuel/outpost/mail"
	"github.com/riverqueue/river"
)

type SendOTPMailArgs struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

func (SendOTPMailArgs) Kind() string {
	return "send-otp-mail"
}

func (SendOTPMailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Minute * 1, ByArgs: true},
	}
}

type SendOTPMailWorker struct {
	river.WorkerDefaults[SendOTPMailArgs]
	resend *mail.ResendMailer
}

func (w *SendOTPMailWorker) Work(ctx context.Context, job *river.Job[SendOTPMailArgs]) error {
	html, htmlErr := mail.RenderOTP(mail.OTPMailData{
		ExpiresIn: "10 minutes",
		Email:     strings.ToLower(job.Args.Email),
		Code:      job.Args.Code,
		Year:      time.Now().Year(),
	})

	if htmlErr != nil {
		log.Printf("Error creating html for OTP code: %s", htmlErr)
		return htmlErr
	}

	err := w.resend.Send(ctx, mail.Email{
		To:      job.Args.Email,
		Subject: "OTP for verification",
		HTML:    html,
	})

	if err != nil {
		log.Printf("Error sending resend email for OTP code: %s", err)
		return err
	}

	return nil

}

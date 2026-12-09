package jobs

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/repositories"
	"github.com/riverqueue/river"
)

const maxExportAttachmentBytes = 30 << 20

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

type ExportResponsesArgs struct {
	FormID      uuid.UUID `json:"form_id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Email       string    `json:"email"`
}

func (ExportResponsesArgs) Kind() string {
	return "export-responses"
}

func (ExportResponsesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Minute, ByArgs: true},
	}
}

type ExportResponsesWorker struct {
	river.WorkerDefaults[ExportResponsesArgs]
	formRepo     *repositories.FormRepository
	responseRepo *repositories.ResponseRepository
	resend       *mail.ResendMailer
}

func (w *ExportResponsesWorker) Timeout(*river.Job[ExportResponsesArgs]) time.Duration {
	return 3 * time.Minute
}

func (w *ExportResponsesWorker) Work(ctx context.Context, job *river.Job[ExportResponsesArgs]) error {
	form, err := w.formRepo.FindById(ctx, job.Args.FormID, job.Args.WorkspaceID)
	if err != nil {
		return fmt.Errorf("export: load form: %w", err)
	}
	responses, err := w.responseRepo.ListForExport(ctx, job.Args.FormID)
	if err != nil {
		return fmt.Errorf("export: load responses: %w", err)
	}
	csv, err := helpers.ResponsesCSV(form.Draft, responses)
	if err != nil {
		return fmt.Errorf("export: build csv: %w", err)
	}
	if len(csv) > maxExportAttachmentBytes {
		return river.JobCancel(fmt.Errorf("export: csv is %d bytes, over the attachment limit", len(csv)))
	}

	title := strings.TrimSpace(form.Title)
	if title == "" {
		title = "Untitled form"
	}
	html, err := mail.RenderExport(mail.ExportMailData{FormTitle: title, Count: len(responses), Year: time.Now().Year()})
	if err != nil {
		return fmt.Errorf("export: render mail: %w", err)
	}

	return w.resend.Send(ctx, mail.Email{
		To:             job.Args.Email,
		Subject:        "Your " + title + " responses",
		HTML:           html,
		IdempotencyKey: fmt.Sprintf("export-%d", job.ID),
		Attachments: []mail.Attachment{{
			Filename: exportFileName(title),
			Content:  base64.StdEncoding.EncodeToString(csv),
		}},
	})
}

func exportFileName(title string) string {
	slug := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if slug == "" {
		slug = "form"
	}
	return slug + "-responses.csv"
}

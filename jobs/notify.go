package jobs

import (
	"context"
	"errors"
	"log"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/model"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// Notify queues a notification for everyone in a workspace. Call it from a
// controller with its job client, or from a job with river.ClientFromContext.
// It only logs failures: a notification must never break what triggered it.
func Notify(ctx context.Context, client *river.Client[pgx.Tx], payload dto.NotificationPayload) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	err := helpers.Retry(ctx, 3, time.Millisecond*300, func() error {
		_, err := client.Insert(ctx, SendNotificationArgs{NotificationPayload: payload}, nil)
		return err
	})
	if err != nil {
		log.Printf("Error queueing %s notification: %s", payload.Event, err)
	}
}

func (w *AdvanceWorkflowRunWorker) notifyFailed(ctx context.Context, runId uuid.UUID) {
	ctx = context.WithoutCancel(ctx)

	run, err := w.runRepo.FindFailed(ctx, runId)
	if errors.Is(err, codes.ErrWorkflowRunNotFound) {
		return
	}
	if err != nil {
		log.Printf("Error getting failed workflow run %s: %s", runId, err)
		return
	}

	name := helpers.FormTitle(run.WorkflowName)
	Notify(ctx, river.ClientFromContext[pgx.Tx](ctx), dto.NotificationPayload{
		WorkspaceID: run.WorkspaceID,
		FormID:      &run.FormID,
		Event:       model.WorkflowRunFailed,
		Title:       `Automation "` + name + `" failed`,
		Body:        `A run of "` + name + `" on "` + helpers.FormTitle(run.FormTitle) + `" failed. Open it to see what went wrong.`,
		Link:        helpers.WorkflowRunsPath(run.FormID, run.WorkflowID),
		Data: map[string]any{
			"run_id":      run.ID,
			"workflow_id": run.WorkflowID,
			"response_id": run.ResponseID,
		},
	})
}

package controllers

import (
	"context"
	"uuid"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/jobs"
	"github.com/cermuel/outpost/model"
)

func (rc *ResponseController) notifySubmitted(ctx context.Context, responseId uuid.UUID, draft dto.ResponseDraft, result dto.SubmitResult) {
	title := helpers.FormTitle(draft.FormTitle)

	jobs.Notify(ctx, rc.jobClient, dto.NotificationPayload{
		WorkspaceID: draft.WorkspaceID,
		FormID:      &draft.FormID,
		Event:       model.ResponseSubmitted,
		Title:       `New response to "` + title + `"`,
		Body:        `Someone just submitted a response to "` + title + `".`,
		Link:        helpers.FormPath(draft.FormID),
		Data:        map[string]any{"response_id": responseId},
	})

	if !result.LimitReached {
		return
	}
	jobs.Notify(ctx, rc.jobClient, dto.NotificationPayload{
		WorkspaceID: draft.WorkspaceID,
		FormID:      &draft.FormID,
		Event:       model.FormLimitReached,
		Title:       `"` + title + `" reached its response limit`,
		Body:        `"` + title + `" is no longer accepting responses. Raise the limit in its settings to keep collecting.`,
		Link:        helpers.FormPath(draft.FormID),
	})
}

package dto

import (
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type WorkflowRunListPayload struct {
	PaginationPayload
	Status string `form:"status" binding:"omitempty,oneof=running waiting done failed cancelled"`
}

type WorkflowRunSummary struct {
	ID         uuid.UUID               `db:"id" json:"id"`
	WorkflowID uuid.UUID               `db:"workflow_id" json:"workflow_id"`
	ResponseID uuid.UUID               `db:"response_id" json:"response_id"`
	VersionID  uuid.UUID               `db:"version_id" json:"version_id"`
	Version    int                     `db:"version" json:"version"`
	Status     model.WorkflowRunStatus `db:"status" json:"status"`
	NodeID     *string                 `db:"node_id" json:"node_id"`
	Error      *string                 `db:"error" json:"error"`
	StartedAt  time.Time               `db:"started_at" json:"started_at"`
	FinishedAt *time.Time              `db:"finished_at" json:"finished_at"`
	ResumeAt   *time.Time              `db:"resume_at" json:"resume_at"`
}

type WorkflowRunDetail struct {
	WorkflowRunSummary
	Steps []model.WorkflowRunStep `json:"steps"`
}

type FailedWorkflowRun struct {
	ID           uuid.UUID `db:"id"`
	WorkflowID   uuid.UUID `db:"workflow_id"`
	ResponseID   uuid.UUID `db:"response_id"`
	WorkspaceID  uuid.UUID `db:"workspace_id"`
	FormID       uuid.UUID `db:"form_id"`
	WorkflowName string    `db:"workflow_name"`
	FormTitle    string    `db:"form_title"`
}

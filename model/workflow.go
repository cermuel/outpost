package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type WorkflowTrigger string

const (
	TriggerStarted   WorkflowTrigger = "started"
	TriggerSubmitted WorkflowTrigger = "submitted"
)

type WorkflowRunStatus string

const (
	RunRunning   WorkflowRunStatus = "running"
	RunWaiting   WorkflowRunStatus = "waiting"
	RunDone      WorkflowRunStatus = "done"
	RunFailed    WorkflowRunStatus = "failed"
	RunCancelled WorkflowRunStatus = "cancelled"
)

type WorkflowStepStatus string

const (
	StepRunning WorkflowStepStatus = "running"
	StepDone    WorkflowStepStatus = "done"
	StepSkipped WorkflowStepStatus = "skipped"
	StepFailed  WorkflowStepStatus = "failed"
)

type NodeKind string

const (
	NodeTrigger   NodeKind = "trigger"
	NodeWait      NodeKind = "wait"
	NodeCondition NodeKind = "condition"
	NodeEmail     NodeKind = "email"
	NodeWebhook   NodeKind = "webhook"
)

type Port string

const (
	PortOut Port = "out"
	PortYes Port = "yes"
	PortNo  Port = "no"
)

type Workflow struct {
	ID              uuid.UUID       `db:"id" json:"id"`
	WorkspaceID     uuid.UUID       `db:"workspace_id" json:"workspace_id"`
	FormID          uuid.UUID       `db:"form_id" json:"form_id"`
	Name            string          `db:"name" json:"name"`
	Trigger         WorkflowTrigger `db:"trigger" json:"trigger"`
	WebhookSecret   *string         `db:"webhook_secret" json:"-"`
	Enabled         bool            `db:"enabled" json:"enabled"`
	Graph           json.RawMessage `db:"graph" json:"graph"`
	ActiveVersionID *uuid.UUID      `db:"active_version_id" json:"active_version_id"`
	CreatedBy       uuid.UUID       `db:"created_by" json:"created_by"`
	UpdatedBy       *uuid.UUID      `db:"updated_by" json:"updated_by"`
	CreatedAt       time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time       `db:"updated_at" json:"updated_at"`
	DeletedAt       *time.Time      `db:"deleted_at" json:"deleted_at"`
}

type WorkflowVersion struct {
	ID          uuid.UUID       `db:"id" json:"id"`
	WorkflowID  uuid.UUID       `db:"workflow_id" json:"workflow_id"`
	Version     int             `db:"version" json:"version"`
	Graph       json.RawMessage `db:"graph" json:"graph"`
	PublishedBy uuid.UUID       `db:"published_by" json:"published_by"`
	CreatedAt   time.Time       `db:"created_at" json:"created_at"`
}

type WorkflowRun struct {
	ID         uuid.UUID         `db:"id" json:"id"`
	WorkflowID uuid.UUID         `db:"workflow_id" json:"workflow_id"`
	ResponseID uuid.UUID         `db:"response_id" json:"response_id"`
	VersionID  uuid.UUID         `db:"version_id" json:"version_id"`
	Status     WorkflowRunStatus `db:"status" json:"status"`
	NodeID     *string           `db:"node_id" json:"node_id"`
	Error      *string           `db:"error" json:"error"`
	StartedAt  time.Time         `db:"started_at" json:"started_at"`
	FinishedAt *time.Time        `db:"finished_at" json:"finished_at"`
	ResumeAt   *time.Time        `db:"resume_at" json:"resume_at"`
}

type WorkflowRunStep struct {
	ID            uuid.UUID          `db:"id" json:"id"`
	WorkflowRunID uuid.UUID          `db:"workflow_run_id" json:"workflow_run_id"`
	NodeID        string             `db:"node_id" json:"node_id"`
	Kind          NodeKind           `db:"kind" json:"kind"`
	Status        WorkflowStepStatus `db:"status" json:"status"`
	Attempts      int                `db:"attempts" json:"attempts"`
	Branch        *Port              `db:"branch" json:"branch"`
	Output        json.RawMessage    `db:"output" json:"output"`
	Error         *string            `db:"error" json:"error"`
	StartedAt     time.Time          `db:"started_at" json:"started_at"`
	FinishedAt    *time.Time         `db:"finished_at" json:"finished_at"`
}

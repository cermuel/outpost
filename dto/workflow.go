package dto

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type WorkflowGraph struct {
	Nodes []WorkflowNode `json:"nodes"`
	Edges []WorkflowEdge `json:"edges"`
}

type WorkflowNode struct {
	ID     string          `json:"id"`
	Kind   model.NodeKind  `json:"kind"`
	X      float64         `json:"x"`
	Y      float64         `json:"y"`
	Config json.RawMessage `json:"config"`
}

type WorkflowEdge struct {
	ID   string     `json:"id"`
	From string     `json:"from"`
	Port model.Port `json:"port"`
	To   string     `json:"to"`
}

type CreateWorkflowPayload struct {
	Name    string                `json:"name" binding:"required"`
	Trigger model.WorkflowTrigger `json:"trigger" binding:"required,oneof=started submitted"`
}

type UpdateWorkflowPayload struct {
	Name          *string                `json:"name" binding:"omitempty,min=1"`
	Trigger       *model.WorkflowTrigger `json:"trigger" binding:"omitempty,oneof=started submitted"`
	WebhookSecret *string                `json:"webhook_secret" binding:"omitempty"`
	Graph         json.RawMessage        `json:"graph" binding:"omitempty"`
}

type WorkflowSummary struct {
	ID        uuid.UUID             `db:"id" json:"id"`
	FormID    uuid.UUID             `db:"form_id" json:"form_id"`
	Name      string                `db:"name" json:"name"`
	Trigger   model.WorkflowTrigger `db:"trigger" json:"trigger"`
	Enabled   bool                  `db:"enabled" json:"enabled"`
	CreatedBy uuid.UUID             `db:"created_by" json:"created_by"`
	UpdatedBy *uuid.UUID            `db:"updated_by" json:"updated_by"`
	CreatedAt time.Time             `db:"created_at" json:"created_at"`
	UpdatedAt time.Time             `db:"updated_at" json:"updated_at"`
	DeletedAt *time.Time            `db:"deleted_at" json:"deleted_at"`
}

type TriggerConfig struct {
	Event model.WorkflowTrigger `json:"event" binding:"required,oneof=started submitted"`
}

type WaitConfig struct {
	Amount int    `json:"amount" binding:"required,min=1"`
	Unit   string `json:"unit" binding:"required,oneof=minutes hours days"`
}

type ConditionConfig struct {
	Kind     string `json:"kind" binding:"required,oneof=field"`
	FieldID  string `json:"fieldId" binding:"required"`
	Operator string `json:"operator" binding:"required,oneof=eq neq contains not_contains gt gte lt lte is_empty is_not_empty"`
	Value    string `json:"value" binding:"required_unless=Operator is_empty Operator is_not_empty"`
}

type EmailConfig struct {
	To      string `json:"to" binding:"required,oneof=field address"`
	FieldID string `json:"fieldId" binding:"required_if=To field"`
	Address string `json:"address" binding:"required_if=To address,omitempty,email"`
	Subject string `json:"subject" binding:"required,max=200"`
	Format  string `json:"format" binding:"required,oneof=text html"`
	Body    string `json:"body" binding:"required_if=Format text"`
	HTML    string `json:"html" binding:"required_if=Format html"`
	From    string `json:"from" binding:"omitempty,max=100"`
}

type WebhookConfig struct {
	URL string `json:"url" binding:"required,url,startswith=https://"`
}

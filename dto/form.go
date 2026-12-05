package dto

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type PublicWorkspace struct {
	Name  string  `json:"name"`
	Logo  *string `json:"logo"`
	Color *string `json:"color"`
}

type PublicForm struct {
	FormID    uuid.UUID        `json:"-"`
	VersionID uuid.UUID        `json:"-"`
	PublicID  string           `json:"public_id"`
	Title     string           `json:"title"`
	Status    model.FormStatus `json:"status"`
	Settings  json.RawMessage  `json:"settings"`
	ClosesAt  *time.Time       `json:"closes_at"`
	Schema    json.RawMessage  `json:"schema"`
	Version   int              `json:"version"`
	Workspace PublicWorkspace  `json:"workspace"`
}

type FormListPayload struct {
	PaginationPayload
	CreatedBy string `form:"created_by" binding:"omitempty,uuid"`
	Status    string `form:"status" binding:"omitempty,oneof=draft published closed"`
}

type FormSummary struct {
	ID          uuid.UUID        `db:"id" json:"id"`
	PublicID    string           `db:"public_id" json:"public_id"`
	Title       string           `db:"title" json:"title"`
	FieldCount  int              `db:"field_count" json:"field_count"`
	Status      model.FormStatus `db:"status" json:"status"`
	CreatedBy   uuid.UUID        `db:"created_by" json:"created_by"`
	CreatedAt   time.Time        `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time        `db:"updated_at" json:"updated_at"`
	PublishedAt *time.Time       `db:"published_at" json:"published_at"`
	ClosesAt    *time.Time       `db:"closes_at" json:"closes_at"`
	DeletedAt   *time.Time       `db:"deleted_at" json:"deleted_at"`
}

type SaveDraftPayload struct {
	Draft json.RawMessage `json:"draft" binding:"required"`
}

type UpdateFormSettingsPayload struct {
	Settings json.RawMessage   `json:"settings" binding:"required"`
	ClosesAt *time.Time        `json:"closes_at"`
	Status   *model.FormStatus `json:"status" binding:"omitempty,oneof=published closed"`
}

type FormSettingsResult struct {
	Status   model.FormStatus `json:"status"`
	ClosesAt *time.Time       `json:"closes_at"`
}

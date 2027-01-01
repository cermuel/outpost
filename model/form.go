package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type FormStatus string

const (
	Draft     FormStatus = "draft"
	Closed    FormStatus = "closed"
	Published FormStatus = "published"
)

type Form struct {
	ID                 uuid.UUID       `db:"id" json:"id"`
	WorkspaceID        uuid.UUID       `db:"workspace_id" json:"workspace_id"`
	PublicID           string          `db:"public_id" json:"public_id"`
	Title              string          `db:"title" json:"title"`
	FieldCount         int             `db:"field_count" json:"field_count"`
	Status             FormStatus      `db:"status" json:"status"`
	Draft              json.RawMessage `db:"draft" json:"draft"`
	Settings           json.RawMessage `db:"settings" json:"settings"`
	CreatedBy          uuid.UUID       `db:"created_by" json:"created_by"`
	UpdatedBy          *uuid.UUID      `db:"updated_by" json:"updated_by"`
	CreatedAt          time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt          *time.Time      `db:"updated_at" json:"updated_at"`
	PublishedAt        *time.Time      `db:"published_at" json:"published_at"`
	DeletedAt          *time.Time      `db:"deleted_at" json:"deleted_at"`
	OpensAt            *time.Time      `db:"opens_at" json:"opens_at"`
	PasswordHash       *string         `db:"password_hash" json:"-"`
	HasPassword        bool            `db:"-" json:"has_password"`
	ClosesAt           *time.Time      `db:"closes_at" json:"closes_at"`
	PublishedVersionID *uuid.UUID      `db:"published_version_id" json:"published_version_id"`
}

type FormVersion struct {
	ID          uuid.UUID       `db:"id" json:"id"`
	FormID      uuid.UUID       `db:"form_id" json:"form_id"`
	Version     int             `db:"version" json:"version"`
	Schema      json.RawMessage `db:"schema" json:"schema"`
	PublishedBy uuid.UUID       `db:"published_by" json:"published_by"`
	CreatedAt   time.Time       `db:"created_at" json:"created_at"`
}

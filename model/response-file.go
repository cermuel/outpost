package model

import (
	"time"
	"uuid"
)

type ResponseFile struct {
	ID           uuid.UUID `db:"id" json:"id"`
	ResponseID   uuid.UUID `db:"response_id" json:"-"`
	FieldID      string    `db:"field_id" json:"field_id"`
	PublicID     string    `db:"public_id" json:"-"`
	ResourceType string    `db:"resource_type" json:"-"`
	URL          string    `db:"url" json:"url"`
	Name         string    `db:"name" json:"name"`
	Mime         string    `db:"mime" json:"mime"`
	Size         int64     `db:"size" json:"size"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}

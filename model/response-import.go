package model

import (
	"time"
	"uuid"
)

type ResponseImport struct {
	ID        uuid.UUID  `db:"id" json:"id"`
	FormID    uuid.UUID  `db:"form_id" json:"form_id"`
	FileName  string     `db:"file_name" json:"file_name"`
	Responses int        `db:"responses" json:"responses"`
	CreatedBy *uuid.UUID `db:"created_by" json:"created_by"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
}

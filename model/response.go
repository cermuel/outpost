package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type Response struct {
	ID          uuid.UUID       `db:"id" json:"id"`
	FormID      uuid.UUID       `db:"form_id" json:"form_id"`
	VersionID   uuid.UUID       `db:"version_id" json:"version_id"`
	Answers     json.RawMessage `db:"answers" json:"answers"`
	Score       *float64        `db:"score" json:"score"`
	MaxScore    *float64        `db:"max_score" json:"max_score"`
	ImportID    *uuid.UUID      `db:"import_id" json:"import_id"`
	Meta        json.RawMessage `db:"meta" json:"meta"`
	StartedAt   time.Time       `db:"started_at" json:"started_at"`
	SubmittedAt *time.Time      `db:"submitted_at" json:"submitted_at"`
}

package dto

import (
	"encoding/json"
	"time"
	"uuid"
)

type ImportColumn struct {
	Column  int      `json:"column"`
	Name    string   `json:"name"`
	Samples []string `json:"samples"`
	Use     string   `json:"use"`
	Type    *string  `json:"type"`
	FieldID *string  `json:"field_id"`
	Options []string `json:"options"`
}

type ImportPreview struct {
	FileName          string         `json:"file_name"`
	Rows              int            `json:"rows"`
	DateOrder         *string        `json:"date_order"`
	DateOrderRequired bool           `json:"date_order_required"`
	RetentionDays     *int           `json:"retention_days"`
	Columns           []ImportColumn `json:"columns"`
}

type ImportDates struct {
	SubmittedAtColumn *int   `json:"submitted_at_column" binding:"omitempty,min=0"`
	DateOrder         string `json:"date_order" binding:"omitempty,oneof=dmy mdy"`
	Timezone          string `json:"timezone" binding:"omitempty,max=64"`
}

type ImportMatch struct {
	Column  int    `json:"column" binding:"min=0"`
	FieldID string `json:"field_id" binding:"required,max=100"`
}

type ImportResponsesOptions struct {
	ImportDates
	Columns []ImportMatch `json:"columns" binding:"required,min=1,max=200,dive"`
}

type ImportQuestion struct {
	Column   int    `json:"column" binding:"min=0"`
	Type     string `json:"type" binding:"required,oneof=short_text long_text email number phone url single_choice multiple_choice dropdown yes_no rating nps date time"`
	Label    string `json:"label" binding:"required,max=500"`
	Required bool   `json:"required"`
}

type ImportFormOptions struct {
	ImportDates
	Title   string           `json:"title" binding:"max=200"`
	Columns []ImportQuestion `json:"columns" binding:"required,min=1,max=200,dive"`
}

type ImportRow struct {
	Answers     json.RawMessage
	Score       *ResponseScore
	SubmittedAt time.Time
	Hash        string
}

type UnmatchedColumn struct {
	Column int    `json:"column"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
}

type ImportResult struct {
	FormID     uuid.UUID         `json:"form_id"`
	ImportID   *uuid.UUID        `json:"import_id"`
	Imported   int               `json:"imported"`
	Duplicates int               `json:"duplicates"`
	Undated    int               `json:"undated"`
	Unmatched  []UnmatchedColumn `json:"unmatched"`
}

type ImportTarget struct {
	ID    string
	Type  string
	Label string
}

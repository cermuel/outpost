package dto

import (
	"encoding/json"
	"time"
	"uuid"
)

type SuccessResponse struct {
	Message string `json:"message,omitempty"`
	Data    any    `json:"data"`
	Meta    *Meta  `json:"meta,omitempty"`
}

type Meta struct {
	Page       *int    `json:"page" binding:"omitempty"`
	Limit      int     `json:"limit"`
	Total      *int64  `json:"total" binding:"omitempty"`
	NextCursor *string `json:"nextCursor"`
	HasMore    *bool   `json:"hasMore"`
}

type ErrorResponse struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}
type ResponseSummary struct {
	ID          uuid.UUID       `db:"id" json:"id"`
	FormID      uuid.UUID       `db:"form_id" json:"form_id"`
	VersionID   uuid.UUID       `db:"version_id" json:"version_id"`
	Answers     json.RawMessage `db:"answers" json:"answers"`
	Score       *float64        `db:"score" json:"score"`
	MaxScore    *float64        `db:"max_score" json:"max_score"`
	ImportID    *uuid.UUID      `db:"import_id" json:"import_id"`
	StartedAt   time.Time       `db:"started_at" json:"started_at"`
	SubmittedAt *time.Time      `db:"submitted_at" json:"submitted_at"`
	DeletedAt   *time.Time      `db:"deleted_at" json:"deleted_at"`
}

type ResponseListPayload struct {
	PaginationPayload
	FormId    string `form:"form_id" binding:"omitempty,uuid"`
	VersionId string `form:"version_id" binding:"omitempty,uuid"`
}

type ResponseDraft struct {
	ID          uuid.UUID
	FormID      uuid.UUID
	Schema      json.RawMessage
	SubmittedAt *time.Time
	FormStatus  string
	OpensAt     *time.Time
	ClosesAt    *time.Time
	Settings    json.RawMessage
	FormTitle   string
	WorkspaceID uuid.UUID
}

type ResponseScore struct {
	Score float64
	Max   float64
}

type SubmitResult struct {
	SubmittedAt time.Time
	// LimitReached is true when this submission took the form's last spot.
	LimitReached bool
}

type SubmitGuard struct {
	FormID     uuid.UUID
	Limit      *int
	OncePer    bool
	Respondent string
	ClientID   string
}

type ClientMeta struct {
	Timezone    string `json:"timezone" binding:"omitempty,max=64"`
	Locale      string `json:"locale" binding:"omitempty,max=35"`
	PageTimes   []int  `json:"page_times" binding:"omitempty,max=100,dive,min=0"`
	Device      string `json:"device" binding:"omitempty,oneof=mobile tablet desktop"`
	Screen      string `json:"screen" binding:"omitempty,max=20"`
	Ref         string `json:"ref" binding:"omitempty,max=100"`
	ClientID    string `json:"client_id" binding:"omitempty,max=64"`
	UtmSource   string `json:"utm_source" binding:"omitempty,max=100"`
	UtmMedium   string `json:"utm_medium" binding:"omitempty,max=100"`
	UtmCampaign string `json:"utm_campaign" binding:"omitempty,max=100"`
	UtmTerm     string `json:"utm_term" binding:"omitempty,max=100"`
	UtmContent  string `json:"utm_content" binding:"omitempty,max=100"`
}

type CreateResponsePayload struct {
	Meta ClientMeta `json:"meta"`
}

type SaveAnswersPayload struct {
	Answers json.RawMessage `json:"answers" binding:"required"`
}

type SubmitResponsePayload struct {
	Answers      json.RawMessage `json:"answers" binding:"required"`
	Meta         ClientMeta      `json:"meta"`
	CaptchaToken string          `json:"captcha_token" binding:"omitempty,max=2048"`
	Trap         string          `json:"trap"`
}

type DeleteResponsesPayload struct {
	IDs []string `json:"ids" binding:"required,min=1,max=100,dive,uuid"`
}

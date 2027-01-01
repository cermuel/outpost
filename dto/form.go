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
	FormID       uuid.UUID        `json:"-"`
	VersionID    uuid.UUID        `json:"-"`
	PublicID     string           `json:"public_id"`
	Title        string           `json:"title"`
	Status       model.FormStatus `json:"status"`
	Settings     json.RawMessage  `json:"settings"`
	OpensAt      *time.Time       `json:"opens_at"`
	ClosesAt     *time.Time       `json:"closes_at"`
	Schema       json.RawMessage  `json:"schema"`
	Version      int              `json:"version"`
	Workspace    PublicWorkspace  `json:"workspace"`
	PasswordHash *string          `json:"-"`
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
	OpensAt     *time.Time       `db:"opens_at" json:"opens_at"`
	ClosesAt    *time.Time       `db:"closes_at" json:"closes_at"`
	DeletedAt   *time.Time       `db:"deleted_at" json:"deleted_at"`
}

type SaveDraftPayload struct {
	Draft json.RawMessage `json:"draft" binding:"required"`
}

type UpdateFormSettingsPayload struct {
	Settings json.RawMessage   `json:"settings" binding:"required"`
	OpensAt  *time.Time        `json:"opens_at"`
	ClosesAt *time.Time        `json:"closes_at" binding:"omitempty,gt"`
	Status   *model.FormStatus `json:"status" binding:"omitempty,oneof=published closed"`
}

type UpdateFormPasswordPayload struct {
	Password *string `json:"password"`
}

type UnlockFormPayload struct {
	Password string `json:"password" binding:"required,max=200"`
}

type FormSettingsResult struct {
	Status   model.FormStatus `json:"status"`
	OpensAt  *time.Time       `json:"opens_at"`
	ClosesAt *time.Time       `json:"closes_at"`
}

type FormInsightPayload struct {
	From *time.Time `form:"from"`
}

type InsightsBucket struct {
	Start     time.Time `json:"start"`
	Visitors  int       `json:"visitors"`
	Started   int       `json:"started"`
	Completed int       `json:"completed"`
}

type InsightsTotals struct {
	Visitors        int   `json:"visitors"`
	Started         int   `json:"started"`
	Completed       int   `json:"completed"`
	AvgCompletionMs int64 `json:"avg_completion_ms"`
}

type InsightsPrevious struct {
	Visitors  int `json:"visitors"`
	Started   int `json:"started"`
	Completed int `json:"completed"`
}

type BreakdownItem struct {
	Key   string `json:"key"`
	Value int    `json:"value"`
}

type FieldReach struct {
	FieldID string `json:"field_id"`
	Reached int    `json:"reached"`
}

type InsightsBreakdown struct {
	Countries []BreakdownItem `json:"countries"`
	Devices   []BreakdownItem `json:"devices"`
	Referrers []BreakdownItem `json:"referrers"`
	Sources   []BreakdownItem `json:"sources"`
	Campaigns []BreakdownItem `json:"campaigns"`
	Links     []InsightsLink  `json:"links"`
	Fields    []FieldReach    `json:"fields"`
}

type FormInsightsResponse struct {
	Unit      string             `json:"unit"`
	From      time.Time          `json:"from"`
	To        time.Time          `json:"to"`
	Buckets   []InsightsBucket   `json:"buckets"`
	Totals    InsightsTotals     `json:"totals"`
	Previous  *InsightsPrevious  `json:"previous"`
	Breakdown *InsightsBreakdown `json:"breakdown"`
}

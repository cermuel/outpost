package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type NotificationEvent string
type NotificationChannel string
type NotificationFrequency string

const (
	ResponseSubmitted NotificationEvent = "response_submitted"
	FormLimitReached  NotificationEvent = "form_limit_reached"
	WorkflowRunFailed NotificationEvent = "workflow_run_failed"
)

const (
	Email NotificationChannel = "email"
	InApp NotificationChannel = "in_app"
)

const (
	Instant NotificationFrequency = "instant"
	Daily   NotificationFrequency = "daily"
	Off     NotificationFrequency = "off"
)

var NotificationEvents = []NotificationEvent{ResponseSubmitted, FormLimitReached, WorkflowRunFailed}
var NotificationChannels = []NotificationChannel{InApp, Email}

// DefaultFrequency applies when a user has not saved a preference. Defaults
// are never written to the database, so they cover existing users too.
func DefaultFrequency(event NotificationEvent, channel NotificationChannel) NotificationFrequency {
	if event == ResponseSubmitted && channel == Email {
		return Daily
	}
	return Instant
}

// VisibleToViewers reports whether members with the viewer role get this event.
func (e NotificationEvent) VisibleToViewers() bool {
	return e != WorkflowRunFailed
}

type NotificationPreference struct {
	ID          uuid.UUID             `db:"id" json:"id"`
	UserID      uuid.UUID             `db:"user_id" json:"user_id"`
	WorkspaceID uuid.UUID             `db:"workspace_id" json:"workspace_id"`
	FormID      *uuid.UUID            `db:"form_id" json:"form_id"`
	Event       NotificationEvent     `db:"event" json:"event"`
	Channel     NotificationChannel   `db:"channel" json:"channel"`
	Frequency   NotificationFrequency `db:"frequency" json:"frequency"`
	UpdatedAt   time.Time             `db:"updated_at" json:"updated_at"`
}

type Notification struct {
	ID            uuid.UUID         `db:"id" json:"id"`
	UserID        uuid.UUID         `db:"user_id" json:"user_id"`
	WorkspaceID   uuid.UUID         `db:"workspace_id" json:"workspace_id"`
	FormID        *uuid.UUID        `db:"form_id" json:"form_id"`
	Event         NotificationEvent `db:"event" json:"event"`
	Title         string            `db:"title" json:"title"`
	Body          string            `db:"body" json:"body"`
	Link          *string           `db:"link" json:"link"`
	Data          json.RawMessage   `db:"data" json:"data"`
	InApp         bool              `db:"in_app" json:"-"`
	DigestPending bool              `db:"digest_pending" json:"-"`
	ReadAt        *time.Time        `db:"read_at" json:"read_at"`
	EmailedAt     *time.Time        `db:"emailed_at" json:"-"`
	CreatedAt     time.Time         `db:"created_at" json:"created_at"`
}

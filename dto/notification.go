package dto

import (
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type CheckNotiPayload struct {
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
	FormID      *uuid.UUID
	Event       model.NotificationEvent
	Channel     model.NotificationChannel
}

// NotificationPayload is one event sent to every member of a workspace.
type NotificationPayload struct {
	WorkspaceID uuid.UUID               `json:"workspace_id"`
	FormID      *uuid.UUID              `json:"form_id"`
	Event       model.NotificationEvent `json:"event"`
	Title       string                  `json:"title"`
	Body        string                  `json:"body"`
	// Link is a frontend path like /forms/123. Emails add the frontend URL.
	Link string         `json:"link"`
	Data map[string]any `json:"data"`
}

// SentNotification is a saved notification and whether it needs an instant email.
type SentNotification struct {
	model.Notification
	EmailNow bool `db:"email_now"`
}

type NotificationListPayload struct {
	Limit  int  `form:"limit,default=20" binding:"min=1,max=100"`
	Page   int  `form:"page,default=1" binding:"min=1"`
	Unread bool `form:"unread"`
}

type NotificationPreferenceQuery struct {
	FormID string `form:"form_id" binding:"omitempty,uuid"`
}

type ResetNotificationPreferenceQuery struct {
	FormID string `form:"form_id" binding:"required,uuid"`
}

type NotificationPreferenceInput struct {
	Event     model.NotificationEvent     `json:"event" binding:"required,oneof=response_submitted form_limit_reached workflow_run_failed"`
	Channel   model.NotificationChannel   `json:"channel" binding:"required,oneof=email in_app"`
	Frequency model.NotificationFrequency `json:"frequency" binding:"required,oneof=instant daily off"`
}

type UpdateNotificationPreferencesPayload struct {
	FormID      string                        `json:"form_id" binding:"omitempty,uuid"`
	Preferences []NotificationPreferenceInput `json:"preferences" binding:"required,min=1,max=20,dive"`
}

type PreferenceSource string

const (
	SourceDefault   PreferenceSource = "default"
	SourceWorkspace PreferenceSource = "workspace"
	SourceForm      PreferenceSource = "form"
)

// ResolvedPreference is the frequency in effect and where it came from.
type ResolvedPreference struct {
	Event     model.NotificationEvent     `json:"event"`
	Channel   model.NotificationChannel   `json:"channel"`
	Frequency model.NotificationFrequency `json:"frequency"`
	Source    PreferenceSource            `json:"source"`
}

type NotificationMail struct {
	UserID        uuid.UUID               `db:"user_id"`
	WorkspaceID   uuid.UUID               `db:"workspace_id"`
	FormID        *uuid.UUID              `db:"form_id"`
	Event         model.NotificationEvent `db:"event"`
	Title         string                  `db:"title"`
	Body          string                  `db:"body"`
	Link          *string                 `db:"link"`
	EmailedAt     *time.Time              `db:"emailed_at"`
	Email         string                  `db:"email"`
	WorkspaceName string                  `db:"workspace_name"`
}

type DigestRecipient struct {
	UserID      uuid.UUID `db:"user_id"`
	WorkspaceID uuid.UUID `db:"workspace_id"`
}

// DigestItem is a group of notifications with the same title and link.
type DigestItem struct {
	Title string  `db:"title"`
	Link  *string `db:"link"`
	Count int     `db:"count"`
}

type Digest struct {
	Email         string
	WorkspaceName string
	Items         []DigestItem
}

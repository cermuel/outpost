package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type WorkspacePlan string

const (
	PlanFree   WorkspacePlan = "free"
	PlanPro    WorkspacePlan = "pro"
	PlanMax    WorkspacePlan = "max"
	PlanCustom WorkspacePlan = "custom"
)

type Workspace struct {
	ID                    uuid.UUID       `db:"id" json:"id"`
	Name                  string          `db:"name" json:"name"`
	Slug                  string          `db:"slug" json:"slug"`
	Plan                  WorkspacePlan   `db:"plan" json:"plan"`
	CreatedBy             uuid.UUID       `db:"created_by" json:"created_by"`
	CreatedAt             time.Time       `db:"created_at" json:"created_at"`
	OnboardingCompletedAt *time.Time      `db:"onboarding_completed_at" json:"onboarding_completed_at"`
	OnboardingResponses   json.RawMessage `db:"onboarding_responses" json:"onboarding_responses"`
	Logo                  *string         `db:"logo" json:"logo"`
	LogoId                *string         `db:"logo_id" json:"logo_id"`
	Color                 *string         `db:"color" json:"color"`
}

type WorkspaceRole string

const (
	OwnerRole  WorkspaceRole = "owner"
	AdminRole  WorkspaceRole = "admin"
	EditorRole WorkspaceRole = "editor"
	ViewerRole WorkspaceRole = "viewer"
)

type WorkspaceMember struct {
	Role        WorkspaceRole `db:"role" json:"role"`
	UserID      uuid.UUID     `db:"user_id" json:"user_id"`
	WorkspaceID uuid.UUID     `db:"workspace_id" json:"workspace_id"`
	CreatedAt   time.Time     `db:"created_at" json:"created_at"`
}

type WorkspaceMemberInvite struct {
	ID          uuid.UUID     `db:"id" json:"id"`
	Role        WorkspaceRole `db:"role" json:"role"`
	Email       string        `db:"email" json:"email"`
	WorkspaceID uuid.UUID     `db:"workspace_id" json:"workspace_id"`
	CreatedAt   time.Time     `db:"created_at" json:"created_at"`
	ExpiresAt   *time.Time    `db:"expires_at" json:"expires_at"`
	AcceptedAt  *time.Time    `db:"accepted_at" json:"accepted_at"`
	InvitedBy   uuid.UUID     `db:"invited_by" json:"invited_by"`
	TokenHash   string        `db:"token_hash" json:"-"`
}

package model

import (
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
	ID        uuid.UUID     `db:"id"`
	Name      string        `db:"name"`
	Slug      string        `db:"slug"`
	Plan      WorkspacePlan `db:"plan"`
	CreatedBy uuid.UUID     `db:"created_by"`
	CreatedAt time.Time     `db:"created_at"`
}

type WorkspaceRole string

const (
	OwnerRole  WorkspaceRole = "owner"
	AdminRole  WorkspaceRole = "admin"
	EditorRole WorkspaceRole = "editor"
	ViewerRole WorkspaceRole = "viewer"
)

type WorkspaceMember struct {
	Role        WorkspaceRole `db:"plan"`
	UserID      uuid.UUID     `db:"user_id"`
	WorkspaceID uuid.UUID     `db:"workspace_id"`
	CreatedAt   time.Time     `db:"created_at"`
}

type WorkspaceMemberInvite struct {
	ID          uuid.UUID     `db:"id"`
	Role        WorkspaceRole `db:"plan"`
	Email       string        `db:"email"`
	WorkspaceID uuid.UUID     `db:"workspace_id"`
	CreatedAt   time.Time     `db:"created_at"`
	ExpiresAt   *time.Time    `db:"expires_at"`
	AcceptedAt  time.Time     `db:"accepted_at"`
	InvitedBy   uuid.UUID     `db:"invited_by"`
	TokenHash   string        `db:"token_hash"`
}


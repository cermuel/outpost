package dto

import (
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type WorkspaceMemberInviteResponse struct {
	ID          uuid.UUID           `json:"id"`
	Role        model.WorkspaceRole `json:"role"`
	Email       string              `json:"email"`
	WorkspaceID uuid.UUID           `json:"workspace_id"`
	CreatedAt   time.Time           `json:"created_at"`
	ExpiresAt   *time.Time          `json:"expires_at"`
	AcceptedAt  *time.Time          `json:"accepted_at"`
	InvitedBy   uuid.UUID           `json:"invited_by"`
}

type WorkspaceMemberWithUserResponse struct {
	Role        model.WorkspaceRole `json:"role"`
	UserID      uuid.UUID           `json:"user_id"`
	WorkspaceID uuid.UUID           `json:"workspace_id"`
	CreatedAt   time.Time           `json:"created_at"`
	User        WorkspaceUser       `json:"user"`
}

type WorkspaceUser struct {
	Email     string  `json:"email"`
	Name      string  `json:"name"`
	AvatarUrl *string `json:"avatar_url"`
}

type InviteMemberPayload struct {
	Role  model.WorkspaceRole `json:"role" binding:"required,oneof=admin editor viewer"`
	Email string              `json:"email" binding:"required,email"`
}
type AcceptInvitePayload struct {
	Token string `json:"token" form:"token" binding:"required"`
	Email string `json:"email" form:"email" binding:"required,email"`
}

type InviteWorkspace struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Logo  *string   `json:"logo"`
	Color *string   `json:"color"`
}

type InviteDetails struct {
	Email       string              `json:"email"`
	Role        model.WorkspaceRole `json:"role"`
	ExpiresAt   time.Time           `json:"expires_at"`
	InviterName string              `json:"inviter_name"`
}

type InvitePreview struct {
	Workspace InviteWorkspace `json:"workspace"`
	Invite    InviteDetails   `json:"invite"`
}

type UpdateMemberRolePayload struct {
	Role model.WorkspaceRole `json:"role" binding:"required,oneof=admin editor viewer"`
}

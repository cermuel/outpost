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

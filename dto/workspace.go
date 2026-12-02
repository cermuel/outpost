package dto

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type CreateWorkspacePayload struct {
	Name         string `json:"name" binding:"required,min=3,max=50"`
	Slug         string `json:"slug" binding:"required,min=3,max=50"`
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type CheckWorkspaceSlugPayload struct {
	Slug string `json:"slug" binding:"required,min=3,max=50"`
}

type GenerateWorkspaceSlugPayload struct {
	Name string `json:"name" binding:"required,min=3,max=50"`
}

type SwitchWorkspacePayload struct {
	WorkspaceId  uuid.UUID `json:"workspace_id" binding:"required"`
	RefreshToken string    `json:"refresh_token" binding:"required"`
}

type MyWorkspace struct {
	ID        uuid.UUID           `db:"id" json:"id"`
	Name      string              `db:"name" json:"name"`
	Slug      string              `db:"slug" json:"slug"`
	Plan      model.WorkspacePlan `db:"plan" json:"plan"`
	CreatedBy uuid.UUID           `db:"created_by" json:"created_by"`
	CreatedAt time.Time           `db:"created_at" json:"created_at"`
	Role      model.WorkspaceRole `db:"role" json:"role"`
	Logo      *string             `db:"logo" json:"logo"`
	Color     *string             `db:"color" json:"color"`
}

type UpdateWorkspacePayload struct {
	Name                *string         `json:"name" binding:"omitempty,min=3,max=50"`
	Color               *string         `json:"color" binding:"omitempty,hexcolor"`
	OnboardingResponses json.RawMessage `json:"onboarding_responses"`
	OnboardingCompleted *bool           `json:"onboarding_completed"`
}

type UpdateWorkspaceLogoPayload struct {
	Logo   string
	LogoId string
}

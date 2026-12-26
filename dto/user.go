package dto

import (
	"mime/multipart"
	"time"
	"uuid"

	"github.com/cermuel/outpost/model"
)

type AuthPayload struct {
	Email    string `json:"email" binding:"email"`
	Password string `json:"password" binding:"min=6,max=72"`
}

type AuthWithCodePayload struct {
	Email string `json:"email" binding:"email"`
	Code  string `json:"code" binding:"min=6,max=6"`
}

type ForgotPasswordPayload struct {
	Email string `json:"email" binding:"email"`
}

type ResetPasswordPayload struct {
	Email    string `json:"email" binding:"required,email"`
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"min=6,max=72"`
}

type ChangePasswordPayload struct {
	Password    string `json:"password" binding:"min=6,max=72"`
	NewPassword string `json:"new_password" binding:"min=6,max=72"`
}

type RegisterPayload struct {
	Name     string `json:"name" binding:"required"`
	Email    string `json:"email" binding:"email"`
	Password string `json:"password" binding:"min=6,max=72"`
}

type Token struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type RefreshBody struct {
	RefreshToken string     `json:"refresh_token" binding:"required"`
	WorkspaceID  *uuid.UUID `json:"workspace_id" binding:"omitempty"`
}

type UserResponse struct {
	ID           uuid.UUID            `json:"id"`
	Email        string               `json:"email"`
	Name         string               `json:"name"`
	AvatarUrl    *string              `json:"avatar_url"`
	CreatedAt    time.Time            `json:"created_at"`
	Role         *model.WorkspaceRole `json:"role,omitempty"`
	WorkspaceID  *uuid.UUID           `json:"workspace_id,omitempty"`
	AccessToken  *Token               `json:"access_token,omitempty"`
	RefreshToken *Token               `json:"refresh_token,omitempty"`
}

type UserWithMembership struct {
	model.User
	WorkspaceID *uuid.UUID           `db:"workspace_id" json:"workspace_id"`
	Role        *model.WorkspaceRole `db:"role" json:"role"`
}

type UploadAvatarPayload struct {
	Image *multipart.FileHeader `form:"image" binding:"required"`
}

type UpdateProfilePayload struct {
	AvatarUrl *string `json:"avatar_url" binding:"omitempty"`
	Name      *string `json:"name" binding:"omitempty"`
}

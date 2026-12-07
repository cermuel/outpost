package codes

import "errors"

var (
	ErrUserExists              = errors.New("User with this email exists")
	ErrUserEmailNotFound       = errors.New("User not found")
	ErrMemmberNotFound         = errors.New("Member not found")
	ErrMemberExists            = errors.New("Member is already in this workspace")
	ErrRefreshInvalid          = errors.New("Invalid refresh token")
	ErrRefreshReused           = errors.New("Refresh token already reused")
	ErrWorkspaceExists         = errors.New("Workspace with this slug exists")
	ErrWorkspaceNotFound       = errors.New("Workspace not found")
	ErrNotWorkspaceMember      = errors.New("Not a member of this workspace")
	ErrInvalidExpiredToken     = errors.New("Invalid or expired token")
	ErrInviteNotFound          = errors.New("Invite not found")
	ErrPublicIdExists          = errors.New("Form with this public_id already exists")
	ErrFormNotFound            = errors.New("Form not found")
	ErrResponseNotFound        = errors.New("Response not found")
	ErrResponseSubmitted       = errors.New("Response already submitted")
	ErrWorkflowNotFound        = errors.New("Workflow not found")
	ErrWorkflowRunNotFound     = errors.New("Workflow run not found")
	ErrWorkflowRunNotRetryable = errors.New("Only failed workflow runs can be retried")
	ErrWorkflowRunInProgress   = errors.New("Workflow run is still in progress")
	ErrWorkflowInactive        = errors.New("Workflow is disabled or deleted")
)

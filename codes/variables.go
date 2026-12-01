package codes

import "errors"

var (
	ErrUserExists        = errors.New("User with this email exists")
	ErrUserEmailNotFound = errors.New("User not found")
	ErrMemmberNotFound   = errors.New("Member not found")
	ErrMemberExists      = errors.New("Member is already in this workspace")
	ErrRefreshInvalid    = errors.New("Invalid refresh token")
	ErrRefreshReused     = errors.New("Refresh token already reused")
)

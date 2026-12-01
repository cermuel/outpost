package helpers

import (
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/model"
)

func UserToUserResponse(user model.User, member *model.WorkspaceMember, accessToken *dto.Token, refreshToken *dto.Token) dto.UserResponse {
	res := dto.UserResponse{
		ID:           user.ID,
		Name:         user.Name,
		Email:        user.Email,
		AvatarUrl:    user.AvatarUrl,
		CreatedAt:    user.CreatedAt,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}

	if member != nil {
		res.Role = &member.Role
		res.WorkspaceID = &member.WorkspaceID
	}

	return res
}

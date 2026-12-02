package controllers

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/api"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/jobs"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"golang.org/x/sync/errgroup"
)

type MemberController struct {
	workspaceRepo  *repositories.WorkspaceRepository
	memberRepo     *repositories.MemberRepository
	refreshRepo    *repositories.RefreshTokenRepository
	tokenService   *services.TokenService
	resend         *mail.ResendMailer
	jobClient      *river.Client[pgx.Tx]
	frontendUrl    string
	authController *AuthController
	cloudinary     *api.Cloudinary
}

func NewMemberController(
	workspaceRepo *repositories.WorkspaceRepository,
	memberRepo *repositories.MemberRepository,
	refreshRepo *repositories.RefreshTokenRepository,
	tokenService *services.TokenService,
	resend *mail.ResendMailer,
	jobClient *river.Client[pgx.Tx],
	frontendUrl string,
	authController *AuthController,
	cloudinary *api.Cloudinary,
) *MemberController {
	return &MemberController{workspaceRepo: workspaceRepo, refreshRepo: refreshRepo, memberRepo: memberRepo, tokenService: tokenService, jobClient: jobClient, frontendUrl: frontendUrl, authController: authController, cloudinary: cloudinary}
}

func (mc *MemberController) InviteMember(c *gin.Context) {
	user := middleware.GetUser(c)

	if !ManageWorkspace(c, *user.WorkspaceId) {
		return
	}

	var payload dto.InviteMemberPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	token, tokenErr := services.GenerateToken()
	if tokenErr != nil {
		log.Printf("Error generating token: %s", tokenErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	expiresAt := time.Now().Add(time.Hour * 24 * 7)
	hash := services.HashToken(token)

	grp, gtxt := errgroup.WithContext(c.Request.Context())

	var workspaceName string
	var userName string

	grp.Go(func() error {
		return mc.memberRepo.Invite(gtxt, model.WorkspaceMemberInvite{Role: payload.Role, Email: payload.Email, WorkspaceID: *user.WorkspaceId, InvitedBy: user.UserID, ExpiresAt: &expiresAt, TokenHash: hash})
	})

	grp.Go(func() error {
		workspace, err := mc.workspaceRepo.FindById(gtxt, *user.WorkspaceId)
		if err == nil {
			workspaceName = workspace.Name
		}
		return err
	})

	grp.Go(func() error {
		user, err := mc.authController.userRepo.FindByEmail(gtxt, user.Email)
		if err == nil {
			userName = user.Name
		}
		return err
	})

	err := grp.Wait()
	if errors.Is(err, codes.ErrMemberExists) {
		respondError(c, http.StatusConflict, "Member with this email exists")
		return
	}
	if err != nil {
		log.Printf("Error generating inviting member: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	link := mc.frontendUrl + "/invite?" + url.Values{
		"email": {payload.Email},
		"token": {token},
	}.Encode()

	helpers.Retry(c.Request.Context(), 3, time.Millisecond*250, func() error {
		_, err := mc.jobClient.Insert(c.Request.Context(), jobs.SendWorkspaceInviteMailArgs{Email: payload.Email, Url: link, InviterName: userName, WorkspaceName: workspaceName}, nil)
		return err
	})

	respondSuccess(c, http.StatusCreated, "Invite sent successfully", nil)
}

func (mc *MemberController) AcceptInvite(c *gin.Context) {
	user := middleware.GetUser(c)

	var payload dto.AcceptInvitePayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	if !strings.EqualFold(strings.TrimSpace(payload.Email), strings.TrimSpace(user.Email)) {
		respondError(c, http.StatusForbidden, "This invite was sent to a different email")
		return
	}

	err := mc.memberRepo.AcceptInvite(c.Request.Context(), services.HashToken(payload.Token), user.Email, user.UserID)

	if errors.Is(err, codes.ErrInvalidExpiredToken) {
		respondError(c, http.StatusBadRequest, "Invalid or expired token")
		return
	}
	if err != nil {
		log.Printf("Error accepting inviting: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Invite accepted successfully", nil)
}

func (mc *MemberController) GetInvite(c *gin.Context) {
	var payload dto.AcceptInvitePayload
	payloadErr := c.ShouldBindQuery(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	invite, err := mc.memberRepo.FindInvite(c.Request.Context(), services.HashToken(payload.Token), payload.Email)

	if errors.Is(err, codes.ErrInvalidExpiredToken) {
		respondError(c, http.StatusBadRequest, "Invalid or expired token")
		return
	}
	if err != nil {
		log.Printf("Error fidning inviting: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Invite fetched successfully", invite)
}

func (mc *MemberController) GetInvites(c *gin.Context) {
	user := middleware.GetUser(c)

	if user.WorkspaceId == nil {
		respondError(c, http.StatusForbidden, "You are not part of a workspace")
		return
	}
	workspaceID := *user.WorkspaceId

	if !ManageWorkspace(c, workspaceID) {
		return
	}

	var payload dto.PaginationPayload
	payloadErr := c.ShouldBindQuery(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	invite, err := mc.memberRepo.GetInvites(c.Request.Context(), workspaceID, payload)

	if err != nil {
		log.Printf("Error getting invites: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Invites fetched successfully", invite.Data, dto.Meta{
		Page:  &invite.Page,
		Limit: invite.Limit,
		Total: &invite.Total,
	})
}

func (mc *MemberController) GetMembers(c *gin.Context) {
	user := middleware.GetUser(c)

	if user.WorkspaceId == nil {
		respondError(c, http.StatusForbidden, "You are not part of a workspace")
		return
	}
	workspaceID := *user.WorkspaceId

	if !ManageWorkspace(c, workspaceID) {
		return
	}

	var payload dto.PaginationPayload
	payloadErr := c.ShouldBindQuery(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	invite, err := mc.memberRepo.GetMembers(c.Request.Context(), workspaceID, payload)

	if err != nil {
		log.Printf("Error finding members: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Members fetched successfully", invite.Data, dto.Meta{
		Page:  &invite.Page,
		Limit: invite.Limit,
		Total: &invite.Total,
	})
}

const roleOwner model.WorkspaceRole = "owner"

func (mc *MemberController) targetMember(c *gin.Context) (workspaceID, targetID uuid.UUID, ok bool) {
	user := middleware.GetUser(c)

	if user.WorkspaceId == nil {
		respondError(c, http.StatusForbidden, "You are not part of a workspace")
		return
	}
	workspaceID = *user.WorkspaceId

	if !ManageWorkspace(c, workspaceID) {
		return
	}

	targetID, err := uuid.Parse(c.Param("user_id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid user id")
		return
	}
	if targetID == user.UserID {
		respondError(c, http.StatusBadRequest, "You can't do this to yourself")
		return
	}

	role, err := mc.memberRepo.FindRole(c.Request.Context(), workspaceID, targetID)
	if errors.Is(err, codes.ErrMemmberNotFound) {
		respondError(c, http.StatusNotFound, "Member not found")
		return
	}
	if err != nil {
		log.Printf("Error finding member role: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if role == roleOwner {
		respondError(c, http.StatusForbidden, "The workspace owner can't be changed")
		return
	}

	return workspaceID, targetID, true
}

func (mc *MemberController) RemoveMember(c *gin.Context) {
	workspaceID, targetID, ok := mc.targetMember(c)
	if !ok {
		return
	}

	err := mc.memberRepo.Remove(c.Request.Context(), workspaceID, targetID)
	if errors.Is(err, codes.ErrMemmberNotFound) {
		respondError(c, http.StatusNotFound, "Member not found")
		return
	}
	if err != nil {
		log.Printf("Error removing member: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Member removed successfully", nil)
}

func (mc *MemberController) UpdateMemberRole(c *gin.Context) {
	var payload dto.UpdateMemberRolePayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	workspaceID, targetID, ok := mc.targetMember(c)
	if !ok {
		return
	}

	err := mc.memberRepo.UpdateRole(c.Request.Context(), workspaceID, targetID, payload.Role)
	if errors.Is(err, codes.ErrMemmberNotFound) {
		respondError(c, http.StatusNotFound, "Member not found")
		return
	}
	if err != nil {
		log.Printf("Error updating member role: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Member role updated successfully", nil)
}

func (mc *MemberController) CancelInvite(c *gin.Context) {
	user := middleware.GetUser(c)

	if user.WorkspaceId == nil {
		respondError(c, http.StatusForbidden, "You are not part of a workspace")
		return
	}
	workspaceID := *user.WorkspaceId

	if !ManageWorkspace(c, workspaceID) {
		return
	}

	inviteID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid invite id")
		return
	}

	err = mc.memberRepo.CancelInvite(c.Request.Context(), workspaceID, inviteID)
	if errors.Is(err, codes.ErrInviteNotFound) {
		respondError(c, http.StatusNotFound, "Invite not found")
		return
	}
	if err != nil {
		log.Printf("Error cancelling invite: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Invite cancelled successfully", nil)
}

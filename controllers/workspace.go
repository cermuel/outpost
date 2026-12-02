package controllers

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/api"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type WorkspaceController struct {
	userRepo       *repositories.UserRepository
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

func NewWorkspaceController(
	userRepo *repositories.UserRepository,
	workspaceRepo *repositories.WorkspaceRepository,
	memberRepo *repositories.MemberRepository,
	refreshRepo *repositories.RefreshTokenRepository,
	tokenService *services.TokenService,
	resend *mail.ResendMailer,
	jobClient *river.Client[pgx.Tx],
	frontendUrl string,
	authController *AuthController,
	cloudinary *api.Cloudinary,
) *WorkspaceController {
	return &WorkspaceController{userRepo: userRepo, refreshRepo: refreshRepo, workspaceRepo: workspaceRepo, memberRepo: memberRepo, tokenService: tokenService, jobClient: jobClient, frontendUrl: frontendUrl, authController: authController, cloudinary: cloudinary}
}

const maxSlugLen = 20

func maxImageBytes(limit int) int {
	num := min(limit, 10)
	return num << 20
}

func (wc *WorkspaceController) CreateWorkspace(c *gin.Context) {
	user := middleware.GetUser(c)

	var payload dto.CreateWorkspacePayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	slugFree, slugErr := wc.workspaceRepo.FreeSlug(c.Request.Context(), payload.Slug)
	if slugErr != nil {
		log.Printf("Error checking if slug exists: %s", slugErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if !slugFree {
		respondError(c, http.StatusConflict, "Workspace with this slug exists")
		return
	}

	workspace, err := wc.workspaceRepo.Create(c.Request.Context(), payload.Name, payload.Slug, user.UserID)
	if errors.Is(err, codes.ErrWorkspaceExists) {
		respondError(c, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		log.Printf("Error creating workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	raw, hash := services.NewRefreshToken()
	userMember, expiresAt, refreshErr := wc.refreshRepo.Rotate(c.Request.Context(), services.HashRefresh(payload.RefreshToken), hash, &workspace.ID)
	if errors.Is(refreshErr, codes.ErrRefreshInvalid) || errors.Is(refreshErr, codes.ErrRefreshReused) {
		respondError(c, http.StatusUnauthorized, refreshErr.Error())
		return
	}
	if refreshErr != nil {
		log.Printf("Error rotating refresh: %s", refreshErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	wc.authController.IssuePair(c, "Workspace created successfully", model.User{
		ID:        userMember.ID,
		Name:      userMember.Name,
		Email:     userMember.Email,
		AvatarUrl: nil,
		CreatedAt: userMember.CreatedAt,
	}, &model.WorkspaceMember{Role: model.OwnerRole, WorkspaceID: workspace.ID}, dto.Token{Token: raw, ExpiresAt: expiresAt})
}

func (wc *WorkspaceController) Update(c *gin.Context) {

	workspaceID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid workspace id")
		return
	}

	var payload dto.UpdateWorkspacePayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	if payload.Name != nil {
		trimmed := strings.TrimSpace(*payload.Name)
		if trimmed == "" {
			respondError(c, http.StatusBadRequest, "Name cannot be empty")
			return
		}
		payload.Name = &trimmed
	}
	if string(payload.OnboardingResponses) == "null" {
		payload.OnboardingResponses = nil
	}

	if payload.Name == nil && payload.Color == nil &&
		payload.OnboardingResponses == nil && payload.OnboardingCompleted == nil {
		respondError(c, http.StatusBadRequest, "Nothing to update")
		return
	}

	if !ManageWorkspace(c, workspaceID) {
		return
	}

	w, err := wc.workspaceRepo.Update(c.Request.Context(), workspaceID, payload)
	if errors.Is(err, codes.ErrWorkspaceNotFound) {
		respondError(c, http.StatusNotFound, "Workspace not found")
		return
	}
	if err != nil {
		log.Printf("Error updating workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workspace updated successfully", w)
}

func (wc *WorkspaceController) WorkspaceSlugAvailability(c *gin.Context) {
	var payload dto.CheckWorkspaceSlugPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	slugFree, slugErr := wc.workspaceRepo.FreeSlug(c.Request.Context(), payload.Slug)
	if slugErr != nil {
		log.Printf("Error checking if slug exists: %s", slugErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if !slugFree {
		respondError(c, http.StatusConflict, "Workspace with this slug exists")
		return
	}

	respondSuccess(c, http.StatusOK, "Workspace slug available", nil)
}

func (wc *WorkspaceController) GenerateWorkspaceSlug(c *gin.Context) {
	var payload dto.GenerateWorkspaceSlugPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	base := helpers.Slugify(payload.Name, maxSlugLen)
	if base == "" {
		base = "workspace"
	}

	slug := base

	for attempt := 0; attempt < 10; attempt++ {
		if attempt > 0 {
			slug = helpers.WithSuffix(base, maxSlugLen, 2+attempt/3)
		}

		free, err := wc.workspaceRepo.FreeSlug(c.Request.Context(), slug)
		if err != nil {
			log.Printf("Error checking if slug exists: %s", err)
			respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
			return
		}

		if free {
			respondSuccess(c, http.StatusOK, "Workspace slug available", gin.H{"slug": slug})
			return
		}
	}

	respondError(c, http.StatusConflict, "Could not find a free slug, try a different name")
}

func (wc *WorkspaceController) GetCurrentWorkspace(c *gin.Context) {
	user := middleware.GetUser(c)
	if user.WorkspaceId == nil {
		respondError(c, http.StatusNotFound, "You are not in a workspace")
		return
	}

	workspace, err := wc.workspaceRepo.FindById(c.Request.Context(), *user.WorkspaceId)

	if errors.Is(err, codes.ErrWorkspaceNotFound) {
		respondError(c, http.StatusNotFound, "Workspace not found")
		return
	}
	if err != nil {
		log.Printf("Error getting workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workspace fetched successfully", workspace)
}

func (wc *WorkspaceController) GetMyWorkspaces(c *gin.Context) {
	user := middleware.GetUser(c)

	workspaces, err := wc.workspaceRepo.GetMine(c.Request.Context(), user.UserID)

	if err != nil {
		log.Printf("Error getting workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workspaces fetched successfully", workspaces)
}

func (wc *WorkspaceController) SwitchWorkspace(c *gin.Context) {
	user := middleware.GetUser(c)

	var payload dto.SwitchWorkspacePayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	workspace, err := wc.workspaceRepo.FindById(c.Request.Context(), payload.WorkspaceId)

	if errors.Is(err, codes.ErrWorkspaceNotFound) {
		respondError(c, http.StatusNotFound, "Workspace not found")
		return
	}
	if err != nil {
		log.Printf("Error getting workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	raw, hash := services.NewRefreshToken()
	userMember, expiresAt, refreshErr := wc.refreshRepo.Rotate(c.Request.Context(), services.HashRefresh(payload.RefreshToken), hash, &workspace.ID)
	if errors.Is(refreshErr, codes.ErrNotWorkspaceMember) {
		respondError(c, http.StatusForbidden, refreshErr.Error())
		return
	}
	if errors.Is(refreshErr, codes.ErrRefreshInvalid) || errors.Is(refreshErr, codes.ErrRefreshReused) {
		respondError(c, http.StatusUnauthorized, refreshErr.Error())
		return
	}
	if refreshErr != nil {
		log.Printf("Error rotating refresh: %s", refreshErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if userMember.ID != user.UserID {
		respondError(c, http.StatusForbidden, "Token mismatch")
		return
	}

	wc.authController.IssuePair(c, "Workspace switched successfully", model.User{
		ID:        userMember.ID,
		Name:      userMember.Name,
		Email:     userMember.Email,
		AvatarUrl: nil,
		CreatedAt: userMember.CreatedAt,
	}, &model.WorkspaceMember{Role: *userMember.Role, WorkspaceID: workspace.ID}, dto.Token{Token: raw, ExpiresAt: expiresAt})
}

func (wc *WorkspaceController) UploadLogo(c *gin.Context) {
	var p dto.UploadAvatarPayload
	workspaceID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid workspace id")
		return
	}
	if !ManageWorkspace(c, workspaceID) {
		return
	}

	if err := c.ShouldBind(&p); err != nil {
		respondError(c, http.StatusBadRequest, "Image is required")
		return
	}

	if p.Image.Size > int64(maxImageBytes(5)) {
		respondError(c, http.StatusRequestEntityTooLarge, "Image must be 5MB or less")
		return
	}

	f, err := p.Image.Open()
	if err != nil {
		respondError(c, http.StatusBadRequest, "Could not read image")
		return
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		respondError(c, http.StatusBadRequest, "Could not read image")
		return
	}

	mime := http.DetectContentType(data)
	if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" {
		respondError(c, http.StatusBadRequest, "Invalid image must be one of jpg, png or webp")

		return
	}

	img, err := wc.cloudinary.UploadImage(c.Request.Context(), data, mime, "outpost/logo")
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "upload failed"})
		return
	}

	oldID, err := wc.workspaceRepo.UpdateLogo(c.Request.Context(), workspaceID, dto.UpdateWorkspaceLogoPayload{
		Logo:   img.SecureURL,
		LogoId: img.PublicID,
	})
	if err != nil {
		wc.cloudinary.DeleteImage(c.Request.Context(), img.PublicID)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if oldID != nil {
		if *oldID != "" {
			helpers.Retry(c.Request.Context(), 2, time.Millisecond*300, func() error {
				return wc.cloudinary.DeleteImage(c.Request.Context(), *oldID)
			})
		}
	}

	respondSuccess(c, http.StatusOK, "Logo updated successfully", nil)
}

func (wc *WorkspaceController) RemoveLogo(c *gin.Context) {
	workspaceID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid workspace id")
		return
	}
	if !ManageWorkspace(c, workspaceID) {
		return
	}

	oldID, err := wc.workspaceRepo.RemoveLogo(c.Request.Context(), workspaceID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if oldID != nil {
		if *oldID != "" {
			helpers.Retry(c.Request.Context(), 2, time.Millisecond*300, func() error {
				return wc.cloudinary.DeleteImage(c.Request.Context(), *oldID)
			})
		}
	}

	respondSuccess(c, http.StatusNoContent, "", nil)
}

func ManageWorkspace(c *gin.Context, workspaceID uuid.UUID) bool {
	user := middleware.GetUser(c)
	allowed := user.WorkspaceId != nil && *user.WorkspaceId == workspaceID &&
		user.Role != nil && (*user.Role == model.AdminRole || *user.Role == model.OwnerRole)
	if !allowed {
		c.AbortWithStatusJSON(http.StatusForbidden, dto.ErrorResponse{Error: "You are not allowed to perform this action"})
	}
	return allowed
}

package controllers

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/cermuel/outpost/api"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/jobs"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type UserController struct {
	userRepo       *repositories.UserRepository
	refreshRepo    *repositories.RefreshTokenRepository
	secret         string
	jobClient      *river.Client[pgx.Tx]
	authController *AuthController
	cloudinary     *api.Cloudinary
}

func NewUserController(userRepo *repositories.UserRepository,
	refreshRepo *repositories.RefreshTokenRepository,
	secret string,
	jobClient *river.Client[pgx.Tx],
	authController *AuthController,
	cloudinary *api.Cloudinary,
) *UserController {
	return &UserController{userRepo: userRepo, refreshRepo: refreshRepo, secret: secret, jobClient: jobClient, authController: authController, cloudinary: cloudinary}
}

func (uc *UserController) UpdateProfile(c *gin.Context) {
	user := middleware.GetUser(c)
	var payload dto.UpdateProfilePayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	if payload.Name != nil {
		name := strings.TrimSpace(*payload.Name)
		if name == "" {
			respondError(c, http.StatusBadRequest, "Name cannot be empty")
			return
		}
		payload.Name = &name
	}

	updatedUser, err := uc.userRepo.UpdateProfile(c.Request.Context(), user.UserID, payload)
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusNotFound, "User not found")
		return
	}
	if err != nil {
		log.Printf("Error updating user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "User updated successfully", helpers.UserToUserResponse(updatedUser, nil, nil, nil))
}

func (uc *UserController) UploadAvatar(c *gin.Context) {
	var payload dto.UploadAvatarPayload
	if err := c.ShouldBind(&payload); err != nil {
		respondError(c, http.StatusBadRequest, "Image is required")
		return
	}

	if payload.Image.Size > int64(maxImageBytes(5)) {
		respondError(c, http.StatusRequestEntityTooLarge, "Image must be 5MB or less")
		return
	}

	f, err := payload.Image.Open()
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
		respondError(c, http.StatusBadRequest, "Image must be a jpg, png or webp")
		return
	}

	img, err := uc.cloudinary.UploadImage(c.Request.Context(), data, mime, "outpost/avatars")
	if err != nil {
		log.Printf("Error uploading avatar: %s", err)
		respondError(c, http.StatusBadGateway, "Upload failed, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Avatar uploaded successfully", gin.H{"avatar_url": img.SecureURL})
}

func (uc *UserController) InitiateUpdateEmail(c *gin.Context) {
	identity := middleware.GetUser(c)

	var payload dto.AuthPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}
	newEmail := strings.ToLower(strings.TrimSpace(payload.Email))

	user, err := uc.userRepo.FindByID(c.Request.Context(), identity.UserID)
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusNotFound, "User not found")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	if !services.ComparePassword(user.Password, payload.Password) {
		respondError(c, http.StatusBadRequest, "Incorrect password")
		return
	}

	_, findErr := uc.userRepo.FindByEmail(c.Request.Context(), newEmail)
	if findErr == nil {
		respondError(c, http.StatusConflict, codes.ErrUserExists.Error())
		return
	}
	if !errors.Is(findErr, codes.ErrUserEmailNotFound) {
		log.Printf("Error checking new email: %s", findErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	otp, otpErr := services.GenerateOTP()
	if otpErr != nil {
		log.Printf("Error generating OTP: %s", otpErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	hashed := services.HashOTP([]byte(uc.secret), emailChangeCode(newEmail, otp))

	sendOTPErr := uc.userRepo.SendCode(c.Request.Context(), user.ID, hashed, time.Now().Add(services.OTPTTL))
	if sendOTPErr != nil {
		log.Printf("Error setting otp: %s", sendOTPErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	mailErr := helpers.Retry(c.Request.Context(), 3, time.Millisecond*300, func() error {
		_, err := uc.jobClient.Insert(c.Request.Context(), jobs.SendOTPMailArgs{Email: newEmail, Code: otp}, nil)
		return err
	})
	if mailErr != nil {
		log.Printf("Error creating mail job for otp code: %s", mailErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "OTP sent to your new email", nil)
}

func (uc *UserController) ConfirmUpdateEmail(c *gin.Context) {
	identity := middleware.GetUser(c)

	var payload dto.AuthWithCodePayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}
	newEmail := strings.ToLower(strings.TrimSpace(payload.Email))

	user, err := uc.userRepo.FindByID(c.Request.Context(), identity.UserID)
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusNotFound, "User not found")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	membership, memberErr := uc.userRepo.FindUserMemberByEmail(c.Request.Context(), user.Email, identity.WorkspaceId)
	if errors.Is(memberErr, codes.ErrNotWorkspaceMember) {
		respondError(c, http.StatusForbidden, "You are not a member of this workspace")
		return
	}
	if memberErr != nil {
		log.Printf("Error finding user membership: %s", memberErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	storedCode, codeExpiresAt, attemptErr := uc.userRepo.ConsumeOTPAttempt(c.Request.Context(), user.ID, services.OTPMaxAttempts)
	if errors.Is(attemptErr, codes.ErrInvalidExpiredToken) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Code")
		return
	}
	if attemptErr != nil {
		log.Printf("Error consuming OTP attempt: %s", attemptErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	if !services.CompareOTP([]byte(uc.secret), storedCode, emailChangeCode(newEmail, payload.Code)) || time.Now().After(codeExpiresAt) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Code")
		return
	}

	updatedUser, updateErr := uc.userRepo.UpdateEmail(c.Request.Context(), user.ID, newEmail)
	if errors.Is(updateErr, codes.ErrUserExists) {
		respondError(c, http.StatusConflict, updateErr.Error())
		return
	}
	if updateErr != nil {
		log.Printf("Error updating email: %s", updateErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	revokeErr := uc.refreshRepo.RevokeAllForUser(c.Request.Context(), user.ID)
	if revokeErr != nil {
		log.Printf("Error revoking sessions: %s", revokeErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	raw, hash := services.NewRefreshToken()
	expiresAt, refreshErr := uc.refreshRepo.Create(c.Request.Context(), user.ID, hash)
	if refreshErr != nil {
		log.Printf("Error creating refresh token: %s", refreshErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	var member *model.WorkspaceMember
	if membership.WorkspaceID != nil && membership.Role != nil {
		member = &model.WorkspaceMember{
			WorkspaceID: *membership.WorkspaceID,
			Role:        *membership.Role,
		}
	}

	uc.authController.IssuePair(c, "Email updated successfully", updatedUser, member, dto.Token{Token: raw, ExpiresAt: expiresAt})
}

func (uc *UserController) ChangePassword(c *gin.Context) {
	user := middleware.GetUser(c)
	var payload dto.ChangePasswordPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	if payload.Password == payload.NewPassword {
		respondError(c, http.StatusBadRequest, "New password must be different from your current password")
		return
	}

	dbUser, err := uc.userRepo.FindByID(c.Request.Context(), user.UserID)

	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusNotFound, "User not found")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	if !services.ComparePassword(dbUser.Password, payload.Password) {
		respondError(c, http.StatusBadRequest, "Invalid password")
		return
	}

	membership, memberErr := uc.userRepo.FindUserMemberByEmail(c.Request.Context(), dbUser.Email, user.WorkspaceId)
	if errors.Is(memberErr, codes.ErrNotWorkspaceMember) {
		respondError(c, http.StatusForbidden, "You are not a member of this workspace")
		return
	}
	if memberErr != nil {
		log.Printf("Error finding user membership: %s", memberErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	hashed, hashErr := services.HashPassword(payload.NewPassword)
	if hashErr != nil {
		log.Printf("Error hashing password: %s", hashErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	resetErr := uc.userRepo.ResetPassword(c.Request.Context(), user.UserID, hashed)

	if errors.Is(resetErr, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusNotFound, "User not found")
		return
	}
	if resetErr != nil {
		log.Printf("Error resetting password: %s", resetErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	revokeErr := uc.refreshRepo.RevokeAllForUser(c.Request.Context(), user.UserID)

	if revokeErr != nil {
		log.Printf("Error revoking sessions: %s", revokeErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	raw, hash := services.NewRefreshToken()
	expiresAt, refreshErr := uc.refreshRepo.Create(c.Request.Context(), user.UserID, hash)
	if refreshErr != nil {
		log.Printf("Error creating refresh token: %s", refreshErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	var member *model.WorkspaceMember
	if membership.WorkspaceID != nil && membership.Role != nil {
		member = &model.WorkspaceMember{
			WorkspaceID: *membership.WorkspaceID,
			Role:        *membership.Role,
		}
	}

	uc.authController.IssuePair(c, "Password updated successfully", dbUser, member, dto.Token{Token: raw, ExpiresAt: expiresAt})
}

func emailChangeCode(email, otp string) string {
	return email + ":" + otp
}

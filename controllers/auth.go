package controllers

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"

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
)

type AuthController struct {
	userRepo     *repositories.UserRepository
	refreshRepo  *repositories.RefreshTokenRepository
	tokenService *services.TokenService
	resend       *mail.ResendMailer
	jobClient    *river.Client[pgx.Tx]
	frontendUrl  string
	secret       string
}

func NewAuthController(
	userRepo *repositories.UserRepository,
	refreshRepo *repositories.RefreshTokenRepository,
	tokenService *services.TokenService,
	resend *mail.ResendMailer,
	jobClient *river.Client[pgx.Tx],
	frontendUrl string,
	secret string,
) *AuthController {
	return &AuthController{userRepo: userRepo, refreshRepo: refreshRepo, tokenService: tokenService, jobClient: jobClient, frontendUrl: frontendUrl, secret: secret}
}

func (ac *AuthController) Register(c *gin.Context) {
	var payload dto.RegisterPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	hash, hashErr := services.HashPassword(payload.Password)
	if hashErr != nil {
		log.Printf("Error hashing password: %s", hashErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	user, err := ac.userRepo.Create(c.Request.Context(), payload.Name, strings.ToLower(strings.TrimSpace(payload.Email)), hash)
	if errors.Is(err, codes.ErrUserExists) {
		respondError(c, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		log.Printf("Error creating user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusCreated, "User created successfully", helpers.UserToUserResponse(user, nil, nil, nil))

}

func (ac *AuthController) Login(c *gin.Context) {
	var payload dto.AuthPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	user, err := ac.userRepo.FindUserMemberByEmail(c.Request.Context(), strings.ToLower(strings.TrimSpace(payload.Email)), nil)
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	passwordMatch := services.ComparePassword(user.Password, payload.Password)
	if !passwordMatch {
		respondError(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	raw, hash := services.NewRefreshToken()
	expiresAt, refreshErr := ac.refreshRepo.Create(c.Request.Context(), user.ID, hash)

	if refreshErr != nil {
		log.Printf("Error creating refresh token: %s", refreshErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	var member *model.WorkspaceMember
	if user.WorkspaceID != nil && user.Role != nil {
		member = &model.WorkspaceMember{
			WorkspaceID: *user.WorkspaceID,
			Role:        *user.Role,
		}
	} else {
		member = nil
	}

	ac.IssuePair(c, "Login successful", model.User{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		AvatarUrl: user.AvatarUrl,
		CreatedAt: user.CreatedAt,
	}, member, dto.Token{Token: raw, ExpiresAt: expiresAt})
}

func (ac *AuthController) Refresh(c *gin.Context) {

	var payload dto.RefreshBody
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	raw, hash := services.NewRefreshToken()

	user, expiresAt, err := ac.refreshRepo.Rotate(c.Request.Context(), services.HashRefresh(payload.RefreshToken), hash, payload.WorkspaceID)
	if errors.Is(err, codes.ErrRefreshInvalid) || errors.Is(err, codes.ErrRefreshReused) {
		respondError(c, http.StatusUnauthorized, err.Error())
		return
	}
	if errors.Is(err, codes.ErrNotWorkspaceMember) {
		respondError(c, http.StatusForbidden, err.Error())
		return
	}
	if err != nil {
		log.Printf("Error rotating refresh: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	var member *model.WorkspaceMember
	if user.WorkspaceID != nil && user.Role != nil {
		member = &model.WorkspaceMember{
			WorkspaceID: *user.WorkspaceID,
			Role:        *user.Role,
		}
	} else {
		member = nil
	}

	ac.IssuePair(c, "Refresh successful", model.User{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		AvatarUrl: user.AvatarUrl,
		CreatedAt: user.CreatedAt,
	}, member, dto.Token{Token: raw, ExpiresAt: expiresAt})

}

func (ac *AuthController) Logout(c *gin.Context) {
	var payload dto.RefreshBody
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	err := ac.refreshRepo.RevokeFamily(c.Request.Context(), services.HashRefresh(payload.RefreshToken))
	if err != nil {
		log.Printf("Error logging out: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusNoContent, "", nil)

}

func (ac *AuthController) IssuePair(c *gin.Context, message string, user model.User, member *model.WorkspaceMember, refreshToken dto.Token) {

	var role model.WorkspaceRole
	var workspaceID uuid.UUID

	if member != nil {
		role = member.Role
		workspaceID = member.WorkspaceID
	}

	token, expiresAt, tokenErr := ac.tokenService.IssueToken(user.Email, role, workspaceID, user.ID)

	if tokenErr != nil {
		log.Printf("Error generating token: %s", tokenErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again later")
		return
	}

	respondSuccess(c, http.StatusOK, message, helpers.UserToUserResponse(user, member, &dto.Token{Token: token, ExpiresAt: expiresAt}, &refreshToken))
}

func (ac *AuthController) ForgotPassword(c *gin.Context) {
	var payload dto.ForgotPasswordPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	user, err := ac.userRepo.FindByEmail(c.Request.Context(), strings.ToLower(strings.TrimSpace(payload.Email)))
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusOK, "We have sent the next steps to your email if it exists")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	token, tokenErr := services.GenerateToken()
	if tokenErr != nil {
		log.Printf("Error generating token: %s", tokenErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	hashed := services.HashToken(token)

	resetErr := ac.userRepo.ForgotPassword(c.Request.Context(), user.ID, hashed, time.Now().Add(services.ResetTokenTTL))
	if errors.Is(resetErr, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusOK, "We have sent the next steps to your email if it exists")
		return
	}
	if resetErr != nil {
		log.Printf("Error setting reset token user: %s", resetErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	mailErr := helpers.Retry(c.Request.Context(), 3, time.Millisecond*300, func() error {
		_, err := ac.jobClient.Insert(c.Request.Context(), jobs.SendResetMailArgs{Email: user.Email, Url: ac.frontendUrl + "/reset-password?email=" + url.QueryEscape(user.Email) + "&token=" + token}, nil)
		return err
	})
	if mailErr != nil {
		log.Printf("Error creating mail job for reset password: %s", mailErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	respondSuccess(c, http.StatusOK, "We have sent the next steps to your email if it exists", nil)
}

func (ac *AuthController) ResetPassword(c *gin.Context) {
	var payload dto.ResetPasswordPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	user, err := ac.userRepo.FindByEmail(c.Request.Context(), strings.ToLower(strings.TrimSpace(payload.Email)))
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Token")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	if user.ResetToken == nil || user.ResetTokenExpiresAt == nil {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Token")
		return
	}

	if !services.CompareToken(*user.ResetToken, payload.Token) || time.Now().After(*user.ResetTokenExpiresAt) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Token")
		return
	}

	hash, hashErr := services.HashPassword(payload.Password)
	if hashErr != nil {
		log.Printf("Error hashing password: %s", hashErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	resetErr := ac.userRepo.ResetPassword(c.Request.Context(), user.ID, hash)
	if errors.Is(resetErr, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Token")
		return
	}
	if resetErr != nil {
		log.Printf("Error resetting password: %s", resetErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	revokeErr := ac.refreshRepo.RevokeAllForUser(c.Request.Context(), user.ID)

	if revokeErr != nil {
		log.Printf("Error revoking sessions: %s", revokeErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Password updated successfully", helpers.UserToUserResponse(user, nil, nil, nil))
}

func (ac *AuthController) Profile(c *gin.Context) {
	user := middleware.GetUser(c)

	profile, err := ac.userRepo.FindUserMemberByEmail(c.Request.Context(), user.Email, user.WorkspaceId)

	if errors.Is(err, codes.ErrNotWorkspaceMember) {
		respondError(c, http.StatusForbidden, "You are not a member of this workspace")
		return
	}
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusNotFound, "User not found")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Profile fetched successfully", dto.UserResponse{
		ID:          profile.ID,
		WorkspaceID: profile.WorkspaceID,
		Email:       profile.Email,
		Name:        profile.Name,
		AvatarUrl:   profile.AvatarUrl,
		CreatedAt:   profile.CreatedAt,
	})

}

func (ac *AuthController) RequestOTP(c *gin.Context) {
	var payload dto.ForgotPasswordPayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	user, err := ac.userRepo.FindByEmail(c.Request.Context(), strings.ToLower(strings.TrimSpace(payload.Email)))
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondSuccess(c, http.StatusOK, "OTP sent to your email", nil)
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	otp, otpErr := services.GenerateOTP()
	if otpErr != nil {
		log.Printf("Error generating OTP: %s", otpErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	hashed := services.HashOTP([]byte(ac.secret), otp)

	sendOTPErr := ac.userRepo.SendCode(c.Request.Context(), user.ID, hashed, time.Now().Add(services.OTPTTL))
	if errors.Is(sendOTPErr, codes.ErrUserEmailNotFound) {
		respondSuccess(c, http.StatusOK, "OTP sent to your email", nil)
		return
	}
	if sendOTPErr != nil {
		log.Printf("Error setting otp: %s", sendOTPErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	mailErr := helpers.Retry(c.Request.Context(), 3, time.Millisecond*300, func() error {
		_, err := ac.jobClient.Insert(c.Request.Context(), jobs.SendOTPMailArgs{Email: user.Email, Code: otp}, nil)
		return err
	})
	if mailErr != nil {
		log.Printf("Error creating mail job for otp code: %s", mailErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	respondSuccess(c, http.StatusOK, "OTP sent to your email", nil)
}

func (ac *AuthController) LoginWithOTP(c *gin.Context) {
	var payload dto.AuthWithCodePayload
	payloadErr := c.ShouldBindJSON(&payload)
	if payloadErr != nil {
		respondValidationError(c, payloadErr)
		return
	}

	user, err := ac.userRepo.FindUserMemberByEmail(c.Request.Context(), strings.ToLower(strings.TrimSpace(payload.Email)), nil)
	if errors.Is(err, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Code")
		return
	}
	if err != nil {
		log.Printf("Error finding user: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	storedCode, codeExpiresAt, attemptErr := ac.userRepo.ConsumeOTPAttempt(c.Request.Context(), user.ID, services.OTPMaxAttempts)
	if errors.Is(attemptErr, codes.ErrInvalidExpiredToken) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Code")
		return
	}
	if attemptErr != nil {
		log.Printf("Error consuming OTP attempt: %s", attemptErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	if !services.CompareOTP([]byte(ac.secret), storedCode, payload.Code) || time.Now().After(codeExpiresAt) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Code")
		return
	}

	verifyErr := ac.userRepo.VerifyCode(c.Request.Context(), user.ID)
	if errors.Is(verifyErr, codes.ErrUserEmailNotFound) {
		respondError(c, http.StatusBadRequest, "Invalid or Expired Code")
		return
	}
	if verifyErr != nil {
		log.Printf("Error verifying OTP: %s", verifyErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	raw, hash := services.NewRefreshToken()
	expiresAt, refreshErr := ac.refreshRepo.Create(c.Request.Context(), user.ID, hash)

	if refreshErr != nil {
		log.Printf("Error creating refresh token: %s", refreshErr)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	var member *model.WorkspaceMember
	if user.WorkspaceID != nil && user.Role != nil {
		member = &model.WorkspaceMember{
			WorkspaceID: *user.WorkspaceID,
			Role:        *user.Role,
		}
	} else {
		member = nil
	}

	ac.IssuePair(c, "Login successful", model.User{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		AvatarUrl: user.AvatarUrl,
		CreatedAt: user.CreatedAt,
	}, member, dto.Token{Token: raw, ExpiresAt: expiresAt})
}

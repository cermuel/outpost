package controllers

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/cermuel/outpost/cache"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

const (
	ReasonPasswordRequired = "password_required"
	ReasonWrongPassword    = "wrong_password"
	maxPasswordBodyBytes   = 4 << 10
)

var unlockLimit = cache.RateLimit{Name: "form-unlock", Limit: 20, Window: 10 * time.Minute}

func (fc *FormController) UpdateFormPassword(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	helpers.LimitBody(c, maxPasswordBodyBytes)
	var payload dto.UpdateFormPasswordPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}
	if msg := helpers.ValidateFormPassword(payload.Password); msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return
	}

	var hash *string
	if payload.Password != nil {
		hashed, err := services.HashPassword(*payload.Password)
		if err != nil {
			log.Printf("Error hashing form password: %s", err)
			respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
			return
		}
		hash = &hashed
	}

	err := fc.formRepo.UpdatePassword(c.Request.Context(), id, workspaceId, user.UserID, hash)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error updating form password: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	message := "Password saved"
	if hash == nil {
		message = "Password removed"
	}
	respondSuccess(c, http.StatusOK, message, gin.H{"has_password": hash != nil})
}

func (fc *FormController) UnlockForm(c *gin.Context) {
	helpers.LimitBody(c, maxPasswordBodyBytes)
	var payload dto.UnlockFormPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	form, err := fc.formRepo.FindByPublicId(c.Request.Context(), c.Param("public_id"))
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "This form doesn't exist")
		return
	}
	if err != nil {
		log.Printf("Error getting public form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if form.PasswordHash == nil {
		respondError(c, http.StatusUnprocessableEntity, "This form doesn't need a password")
		return
	}

	key := form.PublicID + "-" + helpers.RateLimitKey(c)
	allowed, retryAfter, err := fc.limiter.Hit(c.Request.Context(), unlockLimit, key)
	if err != nil {
		log.Printf("%s", err)
	}
	if !allowed {
		helpers.RespondRateLimited(c, "Too many attempts, Please try again later", retryAfter)
		return
	}
	if !services.ComparePassword(*form.PasswordHash, payload.Password) {
		respondReason(c, http.StatusForbidden, "That password isn't right", ReasonWrongPassword)
		return
	}
	if err := fc.limiter.Release(c.Request.Context(), unlockLimit, key); err != nil {
		log.Printf("Error releasing unlock attempt: %s", err)
	}

	token, expiresAt := fc.access.Issue(form.FormID, *form.PasswordHash)
	respondSuccess(c, http.StatusOK, "Form unlocked", gin.H{"token": token, "expires_at": expiresAt.UTC()})
}

func formUnlocked(c *gin.Context, access *services.FormAccess, form dto.PublicForm) bool {
	return form.PasswordHash == nil ||
		access.Valid(c.GetHeader(middleware.FormTokenHeader), form.FormID, *form.PasswordHash)
}

func respondLocked(c *gin.Context, form dto.PublicForm) {
	respondSuccess(c, http.StatusOK, "This form needs a password", gin.H{
		"public_id": form.PublicID,
		"title":     form.Title,
		"locked":    true,
		"settings":  gin.H{"hide_branding": helpers.ParseFormSettings(form.Settings).HideBranding},
		"workspace": form.Workspace,
	})
}

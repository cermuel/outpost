package controllers

import (
	"errors"
	"log"
	"net/http"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/model"
	"github.com/gin-gonic/gin"
)

func (nc *NotificationController) GetPreferences(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var query dto.NotificationPreferenceQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		respondValidationError(c, err)
		return
	}

	nc.respondPreferences(c, workspaceId, optionalUUID(query.FormID), "Notification preferences fetched successfully")
}

func (nc *NotificationController) UpdatePreferences(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var payload dto.UpdateNotificationPreferencesPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}
	for _, p := range payload.Preferences {
		if p.Channel == model.InApp && p.Frequency == model.Daily {
			respondError(c, http.StatusUnprocessableEntity, "In-app notifications can only be instant or off")
			return
		}
	}

	formId := optionalUUID(payload.FormID)
	err := nc.notificationRepo.SavePreferences(c.Request.Context(), middleware.GetUser(c).UserID, workspaceId, formId, payload.Preferences)
	if respondPreferenceError(c, err) {
		return
	}

	nc.respondPreferences(c, workspaceId, formId, "Notification preferences updated")
}

func (nc *NotificationController) ResetFormPreferences(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var query dto.ResetNotificationPreferenceQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		respondValidationError(c, err)
		return
	}

	formId := optionalUUID(query.FormID)
	err := nc.notificationRepo.ResetFormPreferences(c.Request.Context(), middleware.GetUser(c).UserID, workspaceId, *formId)
	if respondPreferenceError(c, err) {
		return
	}

	nc.respondPreferences(c, workspaceId, formId, "Form notification preferences reset")
}

func (nc *NotificationController) respondPreferences(c *gin.Context, workspaceId uuid.UUID, formId *uuid.UUID, message string) {
	user := middleware.GetUser(c)
	preferences, err := nc.notificationRepo.Preferences(c.Request.Context(), user.UserID, workspaceId, formId)
	if respondPreferenceError(c, err) {
		return
	}

	// Viewers never get some events, so don't offer them a switch for those.
	if user.Role != nil && *user.Role == model.ViewerRole {
		visible := make([]dto.ResolvedPreference, 0, len(preferences))
		for _, p := range preferences {
			if p.Event.VisibleToViewers() {
				visible = append(visible, p)
			}
		}
		preferences = visible
	}

	respondSuccess(c, http.StatusOK, message, preferences)
}

func respondPreferenceError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return true
	}
	log.Printf("Error with notification preferences: %s", err)
	respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
	return true
}

// optionalUUID expects a value the binding already validated, or "".
func optionalUUID(raw string) *uuid.UUID {
	if raw == "" {
		return nil
	}
	id := uuid.MustParse(raw)
	return &id
}

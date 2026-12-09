package controllers

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/jobs"
	"github.com/cermuel/outpost/middleware"
	"github.com/gin-gonic/gin"
)

func (rc *ResponseController) ExportResponses(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Form not found")
	if !ok {
		return
	}

	var payload dto.ExportResponsesPayload
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&payload); err != nil {
			respondValidationError(c, err)
			return
		}
	}

	_, err := rc.formRepo.FindById(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error finding form for export: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	email := strings.ToLower(strings.TrimSpace(payload.Email))
	if email == "" {
		email = strings.ToLower(user.Email)
	}

	_, err = rc.jobClient.Insert(c.Request.Context(), jobs.ExportResponsesArgs{FormID: id, WorkspaceID: workspaceId, Email: email}, nil)
	if err != nil {
		log.Printf("Error queueing export: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusAccepted, "Export started", gin.H{"email": email})
}

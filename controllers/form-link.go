package controllers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/repositories"
	"github.com/gin-gonic/gin"
)

const maxRefAttempts = 3

type FormLinkController struct {
	linkRepo *repositories.FormLinkRepository
}

func NewFormLinkController(linkRepo *repositories.FormLinkRepository) *FormLinkController {
	return &FormLinkController{linkRepo: linkRepo}
}

func (lc *FormLinkController) GetLinks(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	formId, ok := formIdParam(c)
	if !ok {
		return
	}

	links, err := lc.linkRepo.List(c.Request.Context(), formId, workspaceId)
	if err != nil {
		log.Printf("Error listing form links: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Links fetched successfully", links)
}

func (lc *FormLinkController) CreateLink(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	formId, ok := formIdParam(c)
	if !ok {
		return
	}

	var payload dto.CreateFormLinkPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}
	payload.Name = strings.TrimSpace(payload.Name)
	base := helpers.LinkRef(payload.Name)
	if base == "" {
		respondError(c, http.StatusUnprocessableEntity, "Name must include at least one letter or number")
		return
	}

	for range maxRefAttempts {
		taken, err := lc.linkRepo.TakenRefs(c.Request.Context(), formId)
		if err != nil {
			log.Printf("Error reading link refs: %s", err)
			respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
			return
		}

		link, err := lc.linkRepo.Create(c.Request.Context(), formId, workspaceId, user.UserID, helpers.NextLinkRef(base, taken), payload)
		if errors.Is(err, codes.ErrFormLinkExists) {
			continue
		}
		if errors.Is(err, codes.ErrFormNotFound) {
			respondError(c, http.StatusNotFound, "Form not found")
			return
		}
		if err != nil {
			log.Printf("Error creating form link: %s", err)
			respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
			return
		}

		respondSuccess(c, http.StatusCreated, "Link created", dto.FormLinkWithStats{FormLink: link})
		return
	}

	respondError(c, http.StatusConflict, "Couldn't create a unique link, Please try again")
}

func (lc *FormLinkController) UpdateLink(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	formId, linkId, ok := linkParams(c)
	if !ok {
		return
	}

	var payload dto.UpdateFormLinkPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}
	payload.Name = strings.TrimSpace(payload.Name)

	link, err := lc.linkRepo.Update(c.Request.Context(), linkId, formId, workspaceId, payload)
	if errors.Is(err, codes.ErrFormLinkNotFound) {
		respondError(c, http.StatusNotFound, "Link not found")
		return
	}
	if err != nil {
		log.Printf("Error updating form link: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Link updated", link)
}

func (lc *FormLinkController) DeleteLink(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	formId, linkId, ok := linkParams(c)
	if !ok {
		return
	}

	err := lc.linkRepo.Delete(c.Request.Context(), linkId, formId, workspaceId)
	if errors.Is(err, codes.ErrFormLinkNotFound) {
		respondError(c, http.StatusNotFound, "Link not found")
		return
	}
	if err != nil {
		log.Printf("Error deleting form link: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Link deleted", nil)
}

func linkParams(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	formId, ok := formIdParam(c)
	if !ok {
		return uuid.Nil(), uuid.Nil(), false
	}
	linkId, ok := helpers.UUIDParam(c, "link_id", "Link not found")
	if !ok {
		return uuid.Nil(), uuid.Nil(), false
	}
	return formId, linkId, true
}

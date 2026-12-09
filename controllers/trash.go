package controllers

import (
	"errors"
	"log"
	"net/http"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/repositories"
	"github.com/gin-gonic/gin"
)

type TrashController struct {
	formRepo      *repositories.FormRepository
	responseRepo  *repositories.ResponseRepository
	workflowRepo  *repositories.WorkflowRepository
	workspaceRepo *repositories.WorkspaceRepository
}

func NewTrashController(formRepo *repositories.FormRepository, responseRepo *repositories.ResponseRepository, workflowRepo *repositories.WorkflowRepository, workspaceRepo *repositories.WorkspaceRepository) *TrashController {
	return &TrashController{formRepo: formRepo, responseRepo: responseRepo, workflowRepo: workflowRepo, workspaceRepo: workspaceRepo}
}

func (tc *TrashController) GetTrashedForms(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	var payload dto.FormListPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	forms, err := tc.formRepo.GetForms(c.Request.Context(), workspaceId, payload, true)
	if err != nil {
		log.Printf("Error getting trashed forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Trashed forms fetched successfully", forms.Data,
		helpers.PageMeta(forms.Page, forms.Limit, forms.Total))
}

func (tc *TrashController) RestoreForm(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Form not found in trash")
	if !ok || !underFormLimit(c, tc.workspaceRepo, tc.formRepo, workspaceId, 1) {
		return
	}

	err := tc.formRepo.Restore(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found in trash")
		return
	}
	if err != nil {
		log.Printf("Error restoring form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Form restored", nil)
}

func (tc *TrashController) RestoreAllForms(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	trashed, err := tc.formRepo.CountTrashed(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error counting trashed forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if !underFormLimit(c, tc.workspaceRepo, tc.formRepo, workspaceId, trashed) {
		return
	}

	restored, err := tc.formRepo.RestoreAll(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error restoring forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Forms restored", gin.H{"restored": restored})
}

func (tc *TrashController) GetTrashedResponses(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	var payload dto.ResponseListPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	responses, err := tc.responseRepo.List(c.Request.Context(), workspaceId, payload, true)
	if err != nil {
		log.Printf("Error getting trashed responses: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Trashed responses fetched successfully", responses.Data,
		helpers.PageMeta(responses.Page, responses.Limit, responses.Total))
}

func (tc *TrashController) RestoreResponse(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Response not found in trash")
	if !ok {
		return
	}

	restored, err := tc.responseRepo.Restore(c.Request.Context(), []uuid.UUID{id}, workspaceId)
	if err != nil {
		log.Printf("Error restoring response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if restored == 0 {
		respondError(c, http.StatusNotFound, "Response not found in trash")
		return
	}

	respondSuccess(c, http.StatusOK, "Response restored", nil)
}

func (tc *TrashController) RestoreAllResponses(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	restored, err := tc.responseRepo.RestoreAll(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error restoring responses: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Responses restored", gin.H{"restored": restored})
}

func (tc *TrashController) GetTrashedAutomations(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	var payload dto.PaginationPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	workflows, err := tc.workflowRepo.ListTrashed(c.Request.Context(), workspaceId, payload)
	if err != nil {
		log.Printf("Error getting trashed workflows: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Trashed workflows fetched successfully", workflows.Data,
		helpers.PageMeta(workflows.Page, workflows.Limit, workflows.Total))
}

func (tc *TrashController) RestoreAutomation(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Workflow not found in trash")
	if !ok {
		return
	}

	err := tc.workflowRepo.Restore(c.Request.Context(), user.UserID, id, workspaceId)
	if errors.Is(err, codes.ErrWorkflowNotFound) {
		respondError(c, http.StatusNotFound, "Workflow not found in trash")
		return
	}
	if err != nil {
		log.Printf("Error restoring workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflow restored", nil)
}

func (tc *TrashController) RestoreAllAutomations(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	restored, err := tc.workflowRepo.RestoreAll(c.Request.Context(), user.UserID, workspaceId)
	if err != nil {
		log.Printf("Error restoring workflows: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflows restored", gin.H{"restored": restored})
}

func (tc *TrashController) PurgeForm(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Form not found in trash")
	if !ok {
		return
	}

	err := tc.formRepo.Purge(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found in trash")
		return
	}
	if err != nil {
		log.Printf("Error purging form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Form permanently deleted", nil)
}

func (tc *TrashController) PurgeAllForms(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	deleted, err := tc.formRepo.PurgeAll(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error purging forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Forms permanently deleted", gin.H{"deleted": deleted})
}

func (tc *TrashController) PurgeResponse(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Response not found in trash")
	if !ok {
		return
	}

	deleted, err := tc.responseRepo.Purge(c.Request.Context(), []uuid.UUID{id}, workspaceId)
	if err != nil {
		log.Printf("Error purging response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if deleted == 0 {
		respondError(c, http.StatusNotFound, "Response not found in trash")
		return
	}

	respondSuccess(c, http.StatusOK, "Response permanently deleted", nil)
}

func (tc *TrashController) PurgeAllResponses(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	deleted, err := tc.responseRepo.PurgeAll(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error purging responses: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Responses permanently deleted", gin.H{"deleted": deleted})
}

func (tc *TrashController) PurgeAutomation(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Automation not found in trash")
	if !ok {
		return
	}

	err := tc.workflowRepo.Purge(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrWorkflowNotFound) {
		respondError(c, http.StatusNotFound, "Automation not found in trash")
		return
	}
	if err != nil {
		log.Printf("Error purging workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Automation permanently deleted", nil)
}

func (tc *TrashController) PurgeAllAutomations(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) {
		return
	}

	deleted, err := tc.workflowRepo.PurgeAll(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error purging workflows: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Automations permanently deleted", gin.H{"deleted": deleted})
}

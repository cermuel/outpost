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
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type WorkflowController struct {
	formRepo     *repositories.FormRepository
	workflowRepo *repositories.WorkflowRepository
	runRepo      *repositories.WorkflowRunRepository
	jobClient    *river.Client[pgx.Tx]
}

func NewWorkflowController(formRepo *repositories.FormRepository, workflowRepo *repositories.WorkflowRepository, runRepo *repositories.WorkflowRunRepository, jobClient *river.Client[pgx.Tx]) *WorkflowController {
	return &WorkflowController{formRepo: formRepo, workflowRepo: workflowRepo, runRepo: runRepo, jobClient: jobClient}
}

func (wc *WorkflowController) CreateWorkflow(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, formId, ok := manageFormWorkflows(c)
	if !ok {
		return
	}

	var payload dto.CreateWorkflowPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	workflowId, err := wc.workflowRepo.Create(c.Request.Context(), user.UserID, workspaceId, formId, payload)

	if err != nil {
		log.Printf("Error creating workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusCreated, "Workflow created successfully", gin.H{"id": workflowId})
}

func (wc *WorkflowController) ListWorkflow(c *gin.Context) {
	workspaceId, formId, ok := manageFormWorkflows(c)
	if !ok {
		return
	}

	var params dto.PaginationPayload
	if err := c.ShouldBindQuery(&params); err != nil {
		respondValidationError(c, err)
		return
	}

	workflows, err := wc.workflowRepo.FindByForm(c.Request.Context(), formId, workspaceId, params)

	if err != nil {
		log.Printf("Error getting workflows: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflows fetched successfully", workflows)
}

func (wc *WorkflowController) GetWorkflow(c *gin.Context) {
	_, workspaceId, formId, id, ok := ManageWorkflow(c)
	if !ok {
		return
	}

	workflow, err := wc.workflowRepo.FindById(c.Request.Context(), id, formId, workspaceId)

	if errors.Is(err, codes.ErrWorkflowNotFound) {
		respondError(c, http.StatusNotFound, "Workflow not found")
		return
	}

	if err != nil {
		log.Printf("Error getting workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflow fetched successfully", workflow)
}

func (wc *WorkflowController) UpdateWorkflow(c *gin.Context) {
	userId, workspaceId, formId, id, ok := ManageWorkflow(c)
	if !ok {
		return
	}

	var payload dto.UpdateWorkflowPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	if payload.Graph != nil {
		if err := dto.ValidateGraph(payload.Graph, "", false); err != nil {
			respondGraphError(c, err)
			return
		}
	}

	err := wc.workflowRepo.Update(c.Request.Context(), userId, id, formId, workspaceId, payload)

	if errors.Is(err, codes.ErrWorkflowNotFound) {
		respondError(c, http.StatusNotFound, "Workflow not found")
		return
	}

	if err != nil {
		log.Printf("Error updating workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflow updated successfully", nil)
}

func (wc *WorkflowController) PublishWorkflow(c *gin.Context) {
	userId, workspaceId, formId, id, ok := ManageWorkflow(c)
	if !ok {
		return
	}

	versionId, err := wc.workflowRepo.PublishWorkflow(c.Request.Context(), id, workspaceId, formId, userId)

	if errors.Is(err, codes.ErrWorkflowNotFound) {
		respondError(c, http.StatusNotFound, "Workflow not found")
		return
	}

	if err != nil {
		log.Printf("Error publishing workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflow published successfully", gin.H{"version_id": versionId})
}

func (wc *WorkflowController) DeleteWorkflow(c *gin.Context) {
	userId, workspaceId, formId, id, ok := ManageWorkflow(c)
	if !ok {
		return
	}

	err := wc.workflowRepo.Delete(c.Request.Context(), userId, id, formId, workspaceId)

	if errors.Is(err, codes.ErrWorkflowNotFound) {
		respondError(c, http.StatusNotFound, "Workflow not found")
		return
	}

	if respondGraphError(c, err) {
		return
	}

	if err != nil {
		log.Printf("Error deleting workflow: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusNoContent, "Workflow deleted successfully", nil)
}

// manageFormWorkflows resolves the workspace and form for /forms/:id/workflows
// and checks the caller may manage forms. On false a response has been written.
func manageFormWorkflows(c *gin.Context) (workspaceId uuid.UUID, formId uuid.UUID, ok bool) {
	workspaceId, ok = inWorkspace(c)
	if !ok {
		return
	}
	formId, ok = helpers.UUIDParam(c, "id", "Form not found")
	if !ok {
		return
	}
	if !ManageForms(c) {
		return workspaceId, formId, false
	}
	return workspaceId, formId, true
}

// ManageWorkflow is manageFormWorkflows plus the :workflow_id param.
// On false a response has been written and the handler must return.
func ManageWorkflow(c *gin.Context) (userId uuid.UUID, workspaceId uuid.UUID, formId uuid.UUID, id uuid.UUID, ok bool) {
	workspaceId, formId, ok = manageFormWorkflows(c)
	if !ok {
		return
	}
	id, ok = helpers.UUIDParam(c, "workflow_id", "Workflow not found")
	if !ok {
		return
	}
	return middleware.GetUser(c).UserID, workspaceId, formId, id, true
}

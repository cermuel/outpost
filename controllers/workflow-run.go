package controllers

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/jobs"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (wc *WorkflowController) ListWorkflowRuns(c *gin.Context) {
	_, workspaceId, formId, workflowId, ok := ManageWorkflow(c)
	if !ok {
		return
	}

	var params dto.WorkflowRunListPayload
	if err := c.ShouldBindQuery(&params); err != nil {
		respondValidationError(c, err)
		return
	}

	runs, err := wc.runRepo.FindByWorkflow(c.Request.Context(), workflowId, formId, workspaceId, params)

	if err != nil {
		log.Printf("Error getting workflow runs: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflow runs fetched successfully", runs)
}

func (wc *WorkflowController) GetWorkflowRun(c *gin.Context) {
	_, workspaceId, formId, workflowId, ok := ManageWorkflow(c)
	if !ok {
		return
	}
	runId, ok := helpers.UUIDParam(c, "run_id", "Workflow run not found")
	if !ok {
		return
	}

	run, err := wc.runRepo.FindById(c.Request.Context(), runId, workflowId, formId, workspaceId)

	if errors.Is(err, codes.ErrWorkflowRunNotFound) {
		respondError(c, http.StatusNotFound, "Workflow run not found")
		return
	}

	if err != nil {
		log.Printf("Error getting workflow run: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Workflow run fetched successfully", run)
}

func (wc *WorkflowController) RetryWorkflowRun(c *gin.Context) {
	_, workspaceId, formId, workflowId, ok := ManageWorkflow(c)
	if !ok {
		return
	}
	runId, ok := helpers.UUIDParam(c, "run_id", "Workflow run not found")
	if !ok {
		return
	}

	err := wc.runRepo.Retry(c.Request.Context(), runId, workflowId, formId, workspaceId, func(ctx context.Context, tx pgx.Tx) error {
		_, err := wc.jobClient.InsertTx(ctx, tx, jobs.AdvanceWorkflowRunArgs{RunId: runId}, nil)
		return err
	})

	switch {
	case errors.Is(err, codes.ErrWorkflowRunNotFound):
		respondError(c, http.StatusNotFound, "Workflow run not found")
	case errors.Is(err, codes.ErrWorkflowRunNotRetryable):
		respondError(c, http.StatusConflict, "Only failed workflow runs can be retried")
	case errors.Is(err, codes.ErrWorkflowRunInProgress):
		respondError(c, http.StatusConflict, "This workflow run is still in progress")
	case errors.Is(err, codes.ErrWorkflowInactive):
		respondError(c, http.StatusConflict, "Enable the workflow before retrying its runs")
	case err != nil:
		log.Printf("Error retrying workflow run: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
	default:
		respondSuccess(c, http.StatusAccepted, "Workflow run queued for retry", gin.H{"id": runId})
	}
}

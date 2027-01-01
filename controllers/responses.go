package controllers

import (
	"errors"
	"log"
	"net/http"
	"time"
	"uuid"

	"github.com/cermuel/outpost/api"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/jobs"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type ResponseController struct {
	formRepo     *repositories.FormRepository
	responseRepo *repositories.ResponseRepository
	fileRepo     *repositories.ResponseFileRepository
	cloudinary   *api.Cloudinary
	jobClient    *river.Client[pgx.Tx]
	access       *services.FormAccess
	turnstile    *api.Turnstile
}

func NewResponseController(formRepo *repositories.FormRepository, responseRepo *repositories.ResponseRepository, fileRepo *repositories.ResponseFileRepository, cloudinary *api.Cloudinary, jobClient *river.Client[pgx.Tx], access *services.FormAccess, turnstile *api.Turnstile) *ResponseController {
	return &ResponseController{formRepo: formRepo, responseRepo: responseRepo, fileRepo: fileRepo, cloudinary: cloudinary, jobClient: jobClient, access: access, turnstile: turnstile}
}

func (rc *ResponseController) CreateResponse(c *gin.Context) {
	var payload dto.CreateResponsePayload
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&payload); err != nil {
			respondValidationError(c, err)
			return
		}
	}

	form, err := rc.formRepo.FindByPublicId(c.Request.Context(), c.Param("public_id"))
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "This form doesn't exist")
		return
	}
	if err != nil {
		log.Printf("Error getting public form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if !helpers.FormIsOpen(string(form.Status), form.OpensAt, form.ClosesAt) {
		respondUnavailable(c, string(form.Status), form.OpensAt, form.ClosesAt)
		return
	}
	if !formUnlocked(c, rc.access, form) {
		respondReason(c, http.StatusForbidden, "This form needs a password", ReasonPasswordRequired)
		return
	}
	err = checkGuard(c.Request.Context(), rc.responseRepo, submitGuard(c, form.FormID, form.Settings, payload.Meta.ClientID))
	if respondBlocked(c, err) {
		return
	}
	if err != nil {
		log.Printf("Error checking response guard: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	id, err := rc.responseRepo.Create(c.Request.Context(), form.FormID, form.VersionID, helpers.BuildResponseMeta(c, payload.Meta))
	if err != nil {
		log.Printf("Error creating response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusCreated, "Response created", gin.H{"id": id, "version": form.Version})
}

func (rc *ResponseController) UpdateResponse(c *gin.Context) {
	id, ok := helpers.UUIDParam(c, "id", "Response not found")
	if !ok {
		return
	}

	helpers.LimitBody(c, helpers.MaxAnswersBytes)
	var payload dto.SaveAnswersPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		if helpers.IsBodyTooLarge(err) {
			respondError(c, http.StatusRequestEntityTooLarge, "Answers are too large")
			return
		}
		respondValidationError(c, err)
		return
	}
	if !helpers.IsJSONObject(payload.Answers) {
		respondError(c, http.StatusUnprocessableEntity, "Answers must be an object keyed by field id")
		return
	}

	draft, err := rc.responseRepo.FindDraft(c.Request.Context(), id)
	if errors.Is(err, codes.ErrResponseNotFound) {
		respondError(c, http.StatusNotFound, "Response not found")
		return
	}
	if err != nil {
		log.Printf("Error finding response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if draft.SubmittedAt != nil {
		respondError(c, http.StatusConflict, "This response has already been submitted")
		return
	}
	if !helpers.FormIsOpen(draft.FormStatus, draft.OpensAt, draft.ClosesAt) {
		respondUnavailable(c, draft.FormStatus, draft.OpensAt, draft.ClosesAt)
		return
	}

	started, err := rc.responseRepo.SaveAnswers(c.Request.Context(), id, helpers.CleanHiddenAnswers(draft.Schema, payload.Answers))
	if errors.Is(err, codes.ErrResponseSubmitted) {
		respondError(c, http.StatusConflict, "This response has already been submitted")
		return
	}
	if err != nil {
		log.Printf("Error saving answers: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if started {
		helpers.Retry(c.Request.Context(), 3, time.Millisecond*300, func() error {
			_, err := rc.jobClient.Insert(c.Request.Context(), jobs.StartWorkflowRunArgs{Event: model.TriggerStarted, ResponseId: id, FormId: draft.FormID}, nil)
			return err
		})
	}

	respondSuccess(c, http.StatusOK, "Answers saved", nil)
}

func (rc *ResponseController) SubmitResponse(c *gin.Context) {
	id, ok := helpers.UUIDParam(c, "id", "Response not found")
	if !ok {
		return
	}

	helpers.LimitBody(c, helpers.MaxAnswersBytes)
	var payload dto.SubmitResponsePayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		if helpers.IsBodyTooLarge(err) {
			respondError(c, http.StatusRequestEntityTooLarge, "Answers are too large")
			return
		}
		respondValidationError(c, err)
		return
	}
	if !helpers.IsJSONObject(payload.Answers) {
		respondError(c, http.StatusUnprocessableEntity, "Answers must be an object keyed by field id")
		return
	}

	draft, err := rc.responseRepo.FindDraft(c.Request.Context(), id)
	if errors.Is(err, codes.ErrResponseNotFound) {
		respondError(c, http.StatusNotFound, "Response not found")
		return
	}
	if err != nil {
		log.Printf("Error finding response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if draft.SubmittedAt != nil {
		respondError(c, http.StatusConflict, "This response has already been submitted")
		return
	}
	if !helpers.FormIsOpen(draft.FormStatus, draft.OpensAt, draft.ClosesAt) {
		respondUnavailable(c, draft.FormStatus, draft.OpensAt, draft.ClosesAt)
		return
	}

	if !rc.filesBelong(c, id, draft.Schema, payload.Answers) {
		return
	}

	if trapped(c, payload) || !rc.passesCaptcha(c, draft.Settings, payload.CaptchaToken) {
		return
	}

	answers := helpers.CleanHiddenAnswers(draft.Schema, payload.Answers)
	score := helpers.ScoreAnswers(draft.Schema, answers)
	guard := submitGuard(c, draft.FormID, draft.Settings, payload.Meta.ClientID)
	result, err := rc.responseRepo.Submit(c.Request.Context(), id, answers, helpers.BuildResponseMeta(c, payload.Meta), score, guard)
	if respondBlocked(c, err) {
		return
	}
	if errors.Is(err, codes.ErrResponseSubmitted) {
		respondError(c, http.StatusConflict, "This response has already been submitted")
		return
	}
	if err != nil {
		log.Printf("Error submitting response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	helpers.Retry(c.Request.Context(), 3, time.Millisecond*300, func() error {
		_, err := rc.jobClient.Insert(c.Request.Context(), jobs.StartWorkflowRunArgs{Event: model.TriggerSubmitted, ResponseId: id, FormId: draft.FormID}, nil)
		return err
	})

	rc.notifySubmitted(c.Request.Context(), id, draft, result)

	respondSuccess(c, http.StatusOK, "Response submitted", gin.H{"id": id, "submitted_at": result.SubmittedAt})
}

func (rc *ResponseController) GetResponses(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var payload dto.ResponseListPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	responses, err := rc.responseRepo.List(c.Request.Context(), workspaceId, payload, false)
	if err != nil {
		log.Printf("Error getting responses: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Responses fetched successfully", responses.Data,
		helpers.PageMeta(responses.Page, responses.Limit, responses.Total))
}

func (rc *ResponseController) GetResponse(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Response not found")
	if !ok {
		return
	}

	response, err := rc.responseRepo.FindById(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrResponseNotFound) {
		respondError(c, http.StatusNotFound, "Response not found")
		return
	}
	if err != nil {
		log.Printf("Error getting response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Response fetched successfully", response)
}

func (rc *ResponseController) DeleteResponse(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Response not found")
	if !ok {
		return
	}

	deleted, err := rc.responseRepo.Delete(c.Request.Context(), []uuid.UUID{id}, workspaceId)
	if err != nil {
		log.Printf("Error deleting response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if deleted == 0 {
		respondError(c, http.StatusNotFound, "Response not found")
		return
	}

	respondSuccess(c, http.StatusOK, "Response moved to trash", nil)
}

func (rc *ResponseController) DeleteResponses(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var payload dto.DeleteResponsesPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	deleted, err := rc.responseRepo.Delete(c.Request.Context(), helpers.ParseUUIDs(payload.IDs), workspaceId)
	if err != nil {
		log.Printf("Error deleting responses: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Responses moved to trash", gin.H{"deleted": deleted})
}

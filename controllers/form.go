package controllers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/api"
	"github.com/cermuel/outpost/cache"
	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

const freeFormLimit = 5

type FormController struct {
	formRepo      *repositories.FormRepository
	workspaceRepo *repositories.WorkspaceRepository
	responseRepo  *repositories.ResponseRepository
	access        *services.FormAccess
	limiter       *cache.RateLimiter
	turnstile     *api.Turnstile
}

func NewFormController(formRepo *repositories.FormRepository, workspaceRepo *repositories.WorkspaceRepository, responseRepo *repositories.ResponseRepository, access *services.FormAccess, limiter *cache.RateLimiter, turnstile *api.Turnstile) *FormController {
	return &FormController{formRepo: formRepo, workspaceRepo: workspaceRepo, responseRepo: responseRepo, access: access, limiter: limiter, turnstile: turnstile}
}

func inWorkspace(c *gin.Context) (uuid.UUID, bool) {
	user := middleware.GetUser(c)
	if user.WorkspaceId == nil {
		respondError(c, http.StatusNotFound, "You are not in a workspace")
		return uuid.Nil(), false
	}
	return *user.WorkspaceId, true
}

func ManageForms(c *gin.Context) bool {
	user := middleware.GetUser(c)
	allowed := user.Role != nil &&
		(*user.Role == model.OwnerRole || *user.Role == model.AdminRole || *user.Role == model.EditorRole)
	if !allowed {
		c.AbortWithStatusJSON(http.StatusForbidden, dto.ErrorResponse{Error: "You are not allowed to perform this action"})
	}
	return allowed
}

func formIdParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusNotFound, "Form not found")
		return uuid.Nil(), false
	}
	return id, true
}

type draftSummary struct {
	Title  string `json:"title"`
	Fields []struct {
		Type string `json:"type"`
	} `json:"fields"`
}

func summarizeDraft(raw json.RawMessage) (string, int, error) {
	var doc draftSummary
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", 0, err
	}
	count := 0
	for _, f := range doc.Fields {
		if helpers.IsQuestionField(f.Type) {
			count++
		}
	}
	title := strings.TrimSpace(doc.Title)
	if len([]rune(title)) > 200 {
		title = string([]rune(title)[:200])
	}
	return title, count, nil
}

const maxDraftBytes = 512 << 10

func underFormLimit(c *gin.Context, workspaceRepo *repositories.WorkspaceRepository, formRepo *repositories.FormRepository, workspaceId uuid.UUID, adding int) bool {
	workspace, err := workspaceRepo.FindById(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error getting workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return false
	}
	if workspace.Plan != model.PlanFree {
		return true
	}

	count, err := formRepo.CountActive(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error counting forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return false
	}
	if count+adding > freeFormLimit {
		respondError(c, http.StatusPaymentRequired, "You've reached the 5 form limit on the free plan. Upgrade to create more.")
		return false
	}
	return true
}

func (fc *FormController) GetForms(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var payload dto.FormListPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	forms, err := fc.formRepo.GetForms(c.Request.Context(), workspaceId, payload, false)
	if err != nil {
		log.Printf("Error getting forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Forms fetched successfully", forms.Data, dto.Meta{
		Page:  &forms.Page,
		Limit: forms.Limit,
		Total: &forms.Total,
	})
}

func (fc *FormController) GetForm(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	form, err := fc.formRepo.FindById(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error getting form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Form fetched successfully", form)
}

func (fc *FormController) CreateForm(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) || !underFormLimit(c, fc.workspaceRepo, fc.formRepo, workspaceId, 1) {
		return
	}

	var id uuid.UUID
	var err error
	for range 5 {
		id, err = fc.formRepo.Create(c.Request.Context(), helpers.NewPublicId(), user.UserID, workspaceId)
		if !errors.Is(err, codes.ErrPublicIdExists) {
			break
		}
	}
	if err != nil {
		log.Printf("Error creating form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	form, err := fc.formRepo.FindById(c.Request.Context(), id, workspaceId)
	if err != nil {
		log.Printf("Error getting created form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusCreated, "Form created successfully", form)
}

func (fc *FormController) UpdateForm(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDraftBytes)

	var payload dto.SaveDraftPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			respondError(c, http.StatusRequestEntityTooLarge, "This form is too large to save")
			return
		}
		respondValidationError(c, err)
		return
	}

	if msg := helpers.ValidateFormDraft(payload.Draft); msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return
	}
	title, fieldCount, err := summarizeDraft(payload.Draft)
	if err != nil {
		respondError(c, http.StatusUnprocessableEntity, "Form content is not valid")
		return
	}

	updatedAt, err := fc.formRepo.UpdateDraft(c.Request.Context(), id, workspaceId, user.UserID, payload.Draft, title, fieldCount)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error updating form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Form saved", gin.H{"updated_at": updatedAt})
}

const maxSettingsBytes = 16 << 10

func (fc *FormController) UpdateFormSettings(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	helpers.LimitBody(c, maxSettingsBytes)

	var payload dto.UpdateFormSettingsPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			respondError(c, http.StatusRequestEntityTooLarge, "These settings are too large to save")
			return
		}
		respondValidationError(c, err)
		return
	}
	if !helpers.IsJSONObject(payload.Settings) {
		respondError(c, http.StatusUnprocessableEntity, "Settings must be an object")
		return
	}
	if msg := helpers.ValidateFormSettings(payload.Settings); msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return
	}

	if helpers.ParseFormSettings(payload.Settings).RequireCaptcha && !fc.turnstile.Enabled() {
		respondError(c, http.StatusUnprocessableEntity, "The captcha isn't available right now")
		return
	}
	if msg := helpers.ValidateFormSchedule(payload.OpensAt, payload.ClosesAt); msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return
	}

	result, err := fc.formRepo.UpdateSettings(c.Request.Context(), id, workspaceId, user.UserID, payload)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error updating form settings: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Settings saved", result)
}

func (fc *FormController) PublishForm(c *gin.Context) {
	user := middleware.GetUser(c)
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	version, err := fc.formRepo.PublishForm(c.Request.Context(), id, workspaceId, user.UserID, helpers.ValidateFormPublish)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	var invalid *codes.FormInvalidError
	if errors.As(err, &invalid) {
		respondError(c, http.StatusUnprocessableEntity, invalid.Reason)
		return
	}
	if err != nil {
		log.Printf("Error publishing form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Form published", gin.H{"version": version})
}

func (fc *FormController) DeleteForm(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	err := fc.formRepo.SoftDelete(c.Request.Context(), id, workspaceId)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error deleting form: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Form moved to trash", nil)
}

func (fc *FormController) GetPublicForm(c *gin.Context) {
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

	reason, err := fc.closedReason(c, form)
	if err != nil {
		log.Printf("Error checking public form limit: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	if reason != "" {
		respondSuccess(c, http.StatusOK, "This form is closed", gin.H{
			"public_id": form.PublicID,
			"title":     form.Title,
			"closed":    true,
			"reason":    reason,
			"opens_at":  form.OpensAt,
			"settings":  form.Settings,
		})
		return
	}

	if !formUnlocked(c, fc.access, form) {
		respondLocked(c, form)
		return
	}

	respondSuccess(c, http.StatusOK, "Form fetched successfully", form)
}

func (fc *FormController) GetAnalytics(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Form not found")
	if !ok {
		return
	}

	var payload dto.FormInsightPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	insights, err := fc.formRepo.GetAnalytics(c.Request.Context(), id, workspaceId, payload)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error getting insights: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Insights fetched successfully", insights)
}

func (fc *FormController) GetFormVersions(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Form not found")
	if !ok {
		return
	}

	versions, err := fc.formRepo.GetFormVersion(c.Request.Context(), id, workspaceId)

	if err != nil {
		log.Printf("Error getting versions: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Versions fetched successfully", versions)
}

func (fc *FormController) closedReason(c *gin.Context, form dto.PublicForm) (string, error) {
	if form.Status == model.Closed || (form.ClosesAt != nil && form.ClosesAt.Before(time.Now())) {
		return ReasonClosed, nil
	}
	if helpers.FormNotOpenYet(string(form.Status), form.OpensAt, form.ClosesAt) {
		return ReasonNotOpenYet, nil
	}
	limit := helpers.ParseFormSettings(form.Settings).ResponseLimit
	if limit == nil {
		return "", nil
	}
	reached, err := fc.responseRepo.LimitReached(c.Request.Context(), form.FormID, *limit)
	if err != nil || !reached {
		return "", err
	}
	return ReasonLimitReached, nil
}

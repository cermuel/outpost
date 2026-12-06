package controllers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/repositories"
	"github.com/gin-gonic/gin"
)

const freeFormLimit = 5

type FormController struct {
	formRepo      *repositories.FormRepository
	workspaceRepo *repositories.WorkspaceRepository
}

func NewFormController(formRepo *repositories.FormRepository, workspaceRepo *repositories.WorkspaceRepository) *FormController {
	return &FormController{formRepo: formRepo, workspaceRepo: workspaceRepo}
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
		if f.Type != "page_break" && f.Type != "statement" {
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

func (fc *FormController) underFormLimit(c *gin.Context, workspaceId uuid.UUID) bool {
	workspace, err := fc.workspaceRepo.FindById(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error getting workspace: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return false
	}
	if workspace.Plan != model.PlanFree {
		return true
	}

	count, err := fc.formRepo.CountActive(c.Request.Context(), workspaceId)
	if err != nil {
		log.Printf("Error counting forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return false
	}
	if count >= freeFormLimit {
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
	if !ok || !ManageForms(c) || !fc.underFormLimit(c, workspaceId) {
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

	// TODO: swap for formschema.Validate(payload.Draft) once that package exists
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

	// TODO: load the draft and run formschema.Validate before publishing
	version, err := fc.formRepo.PublishForm(c.Request.Context(), id, workspaceId, user.UserID)
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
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

func (fc *FormController) RestoreForm(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageWorkspace(c, workspaceId) || !fc.underFormLimit(c, workspaceId) {
		return
	}
	id, ok := formIdParam(c)
	if !ok {
		return
	}

	err := fc.formRepo.Restore(c.Request.Context(), id, workspaceId)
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

	closed := form.Status == model.Closed || (form.ClosesAt != nil && form.ClosesAt.Before(time.Now()))
	if closed {
		respondSuccess(c, http.StatusOK, "This form is closed", gin.H{
			"public_id": form.PublicID,
			"title":     form.Title,
			"closed":    true,
			"settings":  form.Settings,
		})
		return
	}

	respondSuccess(c, http.StatusOK, "Form fetched successfully", form)
}

func (fc *FormController) GetDeletedForms(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}

	var payload dto.FormListPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	forms, err := fc.formRepo.GetForms(c.Request.Context(), workspaceId, payload, true)
	if err != nil {
		log.Printf("Error getting deleted forms: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Deleted forms fetched successfully", forms.Data, dto.Meta{
		Page:  &forms.Page,
		Limit: forms.Limit,
		Total: &forms.Total,
	})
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

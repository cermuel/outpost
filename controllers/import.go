package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/repositories"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

const (
	ReasonDateOrderRequired = "date_order_required"
	ReasonNotPublished      = "not_published"
	importOverheadBytes     = 256 << 10
	importDeadline          = 90 * time.Second
)

type ImportController struct {
	importRepo    *repositories.ResponseImportRepository
	formRepo      *repositories.FormRepository
	workspaceRepo *repositories.WorkspaceRepository
}

func NewImportController(importRepo *repositories.ResponseImportRepository, formRepo *repositories.FormRepository, workspaceRepo *repositories.WorkspaceRepository) *ImportController {
	return &ImportController{importRepo: importRepo, formRepo: formRepo, workspaceRepo: workspaceRepo}
}

func (ic *ImportController) PreviewForm(c *gin.Context) {
	if _, ok := inWorkspace(c); !ok || !ManageForms(c) {
		return
	}
	table, fileName, ok := readImport(c)
	if !ok {
		return
	}
	respondSuccess(c, http.StatusOK, "File read successfully", importPreview(table, fileName, nil, nil))
}

func (ic *ImportController) PreviewResponses(c *gin.Context) {
	form, ok := ic.publishedForm(c)
	if !ok {
		return
	}
	table, fileName, ok := readImport(c)
	if !ok {
		return
	}
	retention := helpers.ParseFormSettings(form.Settings).RetentionDays
	respondSuccess(c, http.StatusOK, "File read successfully",
		importPreview(table, fileName, helpers.ImportTargets(form.Schema), retention))
}

func (ic *ImportController) ImportForm(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) || !underFormLimit(c, ic.workspaceRepo, ic.formRepo, workspaceId, 1) {
		return
	}
	table, fileName, ok := readImport(c)
	if !ok {
		return
	}
	var options dto.ImportFormOptions
	if !importOptions(c, &options) {
		return
	}

	title := helpers.ImportTitle(options.Title, fileName)
	schema, matches, msg := helpers.BuildImportForm(table, title, options.Columns)
	if msg == "" && len(schema) > maxDraftBytes {
		msg = "This form is too large to import"
	}
	if msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return
	}
	rows, ok := buildImportRows(c, table, schema, matches, options.ImportDates)
	if !ok {
		return
	}

	data := repositories.NewImport{WorkspaceID: workspaceId, UserID: middleware.GetUser(c).UserID, FileName: fileName, Rows: rows.Rows}
	var result dto.ImportResult
	var err error
	for range 5 {
		form := repositories.NewImportForm{PublicID: helpers.NewPublicId(), Title: title, FieldCount: len(matches), Schema: schema}
		result, err = ic.importRepo.ImportAsForm(c.Request.Context(), form, data)
		if !errors.Is(err, codes.ErrPublicIdExists) {
			break
		}
	}
	respondImported(c, http.StatusCreated, result, rows, err)
}

func (ic *ImportController) ImportResponses(c *gin.Context) {
	form, ok := ic.publishedForm(c)
	if !ok {
		return
	}
	table, fileName, ok := readImport(c)
	if !ok {
		return
	}
	var options dto.ImportResponsesOptions
	if !importOptions(c, &options) {
		return
	}
	rows, ok := buildImportRows(c, table, form.Schema, options.Columns, options.ImportDates)
	if !ok {
		return
	}

	user := middleware.GetUser(c)
	result, err := ic.importRepo.Import(c.Request.Context(), form, repositories.NewImport{
		WorkspaceID: *user.WorkspaceId, UserID: user.UserID, FileName: fileName, Rows: rows.Rows,
	})
	respondImported(c, http.StatusOK, result, rows, err)
}

func (ic *ImportController) GetImports(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	formId, ok := formIdParam(c)
	if !ok {
		return
	}

	imports, err := ic.importRepo.List(c.Request.Context(), formId, workspaceId)
	if err != nil {
		log.Printf("Error getting imports: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	respondSuccess(c, http.StatusOK, "Imports fetched successfully", imports)
}

func (ic *ImportController) UndoImport(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return
	}
	formId, ok := formIdParam(c)
	if !ok {
		return
	}
	id, ok := helpers.UUIDParam(c, "import_id", "Import not found")
	if !ok {
		return
	}

	deleted, err := ic.importRepo.Undo(c.Request.Context(), id, formId, workspaceId)
	if errors.Is(err, codes.ErrImportNotFound) {
		respondError(c, http.StatusNotFound, "Import not found")
		return
	}
	if err != nil {
		log.Printf("Error undoing import: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	respondSuccess(c, http.StatusOK, "Imported responses moved to trash", gin.H{"deleted": deleted})
}

func (ic *ImportController) publishedForm(c *gin.Context) (repositories.PublishedForm, bool) {
	workspaceId, ok := inWorkspace(c)
	if !ok || !ManageForms(c) {
		return repositories.PublishedForm{}, false
	}
	formId, ok := formIdParam(c)
	if !ok {
		return repositories.PublishedForm{}, false
	}

	form, err := ic.importRepo.FindPublished(c.Request.Context(), formId, workspaceId)
	switch {
	case errors.Is(err, codes.ErrFormNotFound):
		respondError(c, http.StatusNotFound, "Form not found")
	case errors.Is(err, codes.ErrFormNotPublished):
		respondReason(c, http.StatusUnprocessableEntity, "Publish this form before importing responses", ReasonNotPublished)
	case err != nil:
		log.Printf("Error finding form for import: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
	default:
		return form, true
	}
	return repositories.PublishedForm{}, false
}

func readImport(c *gin.Context) (helpers.ImportTable, string, bool) {
	connection := http.NewResponseController(c.Writer)
	_ = connection.SetReadDeadline(time.Now().Add(importDeadline))
	_ = connection.SetWriteDeadline(time.Now().Add(importDeadline))

	helpers.LimitBody(c, helpers.MaxImportBytes+importOverheadBytes)
	header, err := c.FormFile("file")
	if helpers.IsBodyTooLarge(err) || (err == nil && header.Size > helpers.MaxImportBytes) {
		respondError(c, http.StatusRequestEntityTooLarge, "Files must be 5MB or less")
		return helpers.ImportTable{}, "", false
	}
	if err != nil {
		respondError(c, http.StatusBadRequest, "A CSV file is required")
		return helpers.ImportTable{}, "", false
	}

	file, err := header.Open()
	if err != nil {
		respondError(c, http.StatusBadRequest, "Could not read file")
		return helpers.ImportTable{}, "", false
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		respondError(c, http.StatusBadRequest, "Could not read file")
		return helpers.ImportTable{}, "", false
	}

	table, msg := helpers.ReadImport(data)
	if msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return table, "", false
	}
	return table, helpers.SafeFileName(header.Filename), true
}

func importOptions(c *gin.Context, options any) bool {
	if err := json.Unmarshal([]byte(c.PostForm("options")), options); err != nil {
		respondError(c, http.StatusBadRequest, "Import options must be valid JSON")
		return false
	}
	if err := binding.Validator.ValidateStruct(options); err != nil {
		respondValidationError(c, err)
		return false
	}
	return true
}

func importPreview(table helpers.ImportTable, fileName string, targets []dto.ImportTarget, retention *int) dto.ImportPreview {
	columns := helpers.PreviewImport(table, targets)
	order, required := helpers.PreviewDateOrder(table, columns)
	return dto.ImportPreview{
		FileName:          fileName,
		Rows:              len(table.Rows),
		DateOrder:         order,
		DateOrderRequired: required,
		RetentionDays:     retention,
		Columns:           columns,
	}
}

func buildImportRows(c *gin.Context, table helpers.ImportTable, schema json.RawMessage, matches []dto.ImportMatch, dates dto.ImportDates) (helpers.ImportedRows, bool) {
	plan, msg := helpers.PlanImport(table, schema, matches, dates)
	if msg != "" {
		respondError(c, http.StatusUnprocessableEntity, msg)
		return helpers.ImportedRows{}, false
	}
	if !plan.ResolveDateOrder(table) {
		respondReason(c, http.StatusUnprocessableEntity, "Choose whether dates start with the day or the month", ReasonDateOrderRequired)
		return helpers.ImportedRows{}, false
	}
	rows, err := plan.Rows(table)
	if err != nil {
		log.Printf("%s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return rows, false
	}
	return rows, true
}

func respondImported(c *gin.Context, status int, result dto.ImportResult, rows helpers.ImportedRows, err error) {
	if errors.Is(err, codes.ErrFormNotFound) {
		respondError(c, http.StatusNotFound, "Form not found")
		return
	}
	if err != nil {
		log.Printf("Error importing responses: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}
	result.Undated = rows.Undated
	result.Unmatched = rows.Unmatched
	respondSuccess(c, status, "Responses imported", result)
}

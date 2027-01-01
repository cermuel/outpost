package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"time"
	"uuid"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/model"
	"github.com/gin-gonic/gin"
)

const uploadOverheadBytes = 64 << 10

type uploadFilePayload struct {
	FieldID string                `form:"field_id" binding:"required,max=100"`
	File    *multipart.FileHeader `form:"file" binding:"required"`
}

func (rc *ResponseController) UploadFile(c *gin.Context) {
	id, ok := helpers.UUIDParam(c, "id", "Response not found")
	if !ok {
		return
	}

	helpers.LimitBody(c, helpers.MaxResponseFileBytes+uploadOverheadBytes)
	var payload uploadFilePayload
	if err := c.ShouldBind(&payload); err != nil {
		if helpers.IsBodyTooLarge(err) {
			respondError(c, http.StatusRequestEntityTooLarge, "Files must be 10MB or less")
			return
		}
		respondError(c, http.StatusBadRequest, "A file and field_id are required")
		return
	}
	if payload.File.Size > helpers.MaxResponseFileBytes {
		respondError(c, http.StatusRequestEntityTooLarge, "Files must be 10MB or less")
		return
	}

	draft, ok := rc.openDraft(c, id)
	if !ok || !rc.canAttach(c, draft, payload.FieldID) {
		return
	}

	data, ok := readUpload(c, payload.File)
	if !ok {
		return
	}

	file, err := rc.storeFile(c, draft, payload.FieldID, payload.File, data)
	if err != nil {
		log.Printf("Error uploading response file: %s", err)
		respondError(c, http.StatusBadGateway, "Upload failed, Please try again")
		return
	}

	respondSuccess(c, http.StatusCreated, "File uploaded", file)
}

func (rc *ResponseController) DeleteFile(c *gin.Context) {
	id, ok := helpers.UUIDParam(c, "id", "Response not found")
	if !ok {
		return
	}
	fileId, ok := helpers.UUIDParam(c, "file_id", "File not found")
	if !ok {
		return
	}

	file, err := rc.fileRepo.DeleteUnsubmitted(c.Request.Context(), id, fileId)
	if errors.Is(err, codes.ErrResponseFileNotFound) {
		respondError(c, http.StatusNotFound, "File not found")
		return
	}
	if err != nil {
		log.Printf("Error deleting response file: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	helpers.Retry(c.Request.Context(), 2, time.Millisecond*300, func() error {
		return rc.cloudinary.DeleteFile(c.Request.Context(), file.PublicID, file.ResourceType)
	})

	respondSuccess(c, http.StatusOK, "File removed", nil)
}

func (rc *ResponseController) openDraft(c *gin.Context, id uuid.UUID) (dto.ResponseDraft, bool) {
	draft, err := rc.responseRepo.FindDraft(c.Request.Context(), id)
	switch {
	case errors.Is(err, codes.ErrResponseNotFound):
		respondError(c, http.StatusNotFound, "Response not found")
	case err != nil:
		log.Printf("Error finding response: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
	case draft.SubmittedAt != nil:
		respondError(c, http.StatusConflict, "This response has already been submitted")
	case !helpers.FormIsOpen(draft.FormStatus, draft.OpensAt, draft.ClosesAt):
		respondUnavailable(c, draft.FormStatus, draft.OpensAt, draft.ClosesAt)
	default:
		return draft, true
	}
	return draft, false
}

func (rc *ResponseController) canAttach(c *gin.Context, draft dto.ResponseDraft, fieldId string) bool {
	if !helpers.FileFieldIDs(draft.Schema)[fieldId] {
		respondError(c, http.StatusUnprocessableEntity, "This question doesn't accept files")
		return false
	}
	count, err := rc.fileRepo.CountForField(c.Request.Context(), draft.ID, fieldId)
	if err != nil {
		log.Printf("Error counting response files: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return false
	}
	if count >= helpers.MaxFilesPerField {
		respondError(c, http.StatusUnprocessableEntity, "You can upload up to 10 files per question")
		return false
	}
	return true
}

func readUpload(c *gin.Context, header *multipart.FileHeader) ([]byte, bool) {
	f, err := header.Open()
	if err != nil {
		respondError(c, http.StatusBadRequest, "Could not read file")
		return nil, false
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, helpers.MaxResponseFileBytes+1))
	if err != nil || len(data) == 0 {
		respondError(c, http.StatusBadRequest, "Could not read file")
		return nil, false
	}
	if len(data) > helpers.MaxResponseFileBytes {
		respondError(c, http.StatusRequestEntityTooLarge, "Files must be 10MB or less")
		return nil, false
	}
	return data, true
}

func (rc *ResponseController) storeFile(c *gin.Context, draft dto.ResponseDraft, fieldId string, header *multipart.FileHeader, data []byte) (model.ResponseFile, error) {
	name := helpers.SafeFileName(header.Filename)
	info, err := rc.cloudinary.UploadFile(c.Request.Context(), data, name, "outpost/responses/"+draft.FormID.String())
	if err != nil {
		return model.ResponseFile{}, err
	}

	file, err := rc.fileRepo.Create(c.Request.Context(), model.ResponseFile{
		ResponseID:   draft.ID,
		FieldID:      fieldId,
		PublicID:     info.PublicID,
		ResourceType: info.ResourceType,
		URL:          info.SecureURL,
		Name:         name,
		Mime:         helpers.FileMime(header.Header.Get("Content-Type"), data),
		Size:         int64(len(data)),
	})
	if err != nil {
		rc.cloudinary.DeleteFile(c.Request.Context(), info.PublicID, info.ResourceType)
		return model.ResponseFile{}, err
	}
	return file, nil
}

func (rc *ResponseController) filesBelong(c *gin.Context, id uuid.UUID, schema, answers json.RawMessage) bool {
	fields := helpers.FileFieldIDs(schema)
	if len(fields) == 0 {
		return true
	}
	refs, ok := helpers.AnswerFileRefs(answers, fields)
	if !ok {
		respondReason(c, http.StatusUnprocessableEntity, "File answers must be a list of uploaded files", ReasonFilesInvalid)
		return false
	}
	owned, err := rc.fileRepo.AllOwned(c.Request.Context(), id, refs)
	if err != nil {
		log.Printf("Error checking response files: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return false
	}
	if !owned {
		respondReason(c, http.StatusUnprocessableEntity, "Some files weren't uploaded to this response", ReasonFilesInvalid)
		return false
	}
	return true
}

package dto

type ExportResponsesPayload struct {
	Email string `json:"email" binding:"omitempty,email,max=254"`
}

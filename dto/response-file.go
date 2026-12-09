package dto

type FileAnswer struct {
	ID string `json:"id"`
}

type FileRef struct {
	FieldID string
	FileID  string
}

package dto

type SuccessResponse struct {
	Message string `json:"message,omitempty"`
	Data    any    `json:"data"`
	Meta    *Meta  `json:"meta,omitempty"`
}

type Meta struct {
	Page       *int    `json:"page" binding:"omitempty"`
	Limit      int     `json:"limit"`
	Total      *int64  `json:"total" binding:"omitempty"`
	NextCursor *string `json:"nextCursor"`
	HasMore    *bool   `json:"hasMore"`
}

type ErrorResponse struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}

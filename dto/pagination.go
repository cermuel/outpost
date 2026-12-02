package dto

type PaginationPayload struct {
	Limit  int    `form:"limit,default=10" binding:"min=10,max=100"`
	Page   int    `form:"page,default=1" binding:"min=1"`
	Order  string `form:"order,default=DESC" binding:"omitempty,oneof=ASC DESC"`
	Sort   string `form:"sort" binding:"omitempty"`
	Search string `form:"search" binding:"omitempty"`
}

type PaginationResponse[T any] struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
	Data  []T   `json:"data"`
}

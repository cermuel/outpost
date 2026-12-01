package controllers

import (
	"net/http"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/validation"
	"github.com/gin-gonic/gin"
)

func respondSuccess(c *gin.Context, code int, message string, data any) {
	c.JSON(code, dto.SuccessResponse{Message: message, Data: data})
}

func respondError(c *gin.Context, code int, error string) {
	c.JSON(code, dto.ErrorResponse{Error: error})

}

func respondValidationError(c *gin.Context, err error) {
	message, details := validation.Explain(err)
	c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: message, Details: details})
}

func respondList(c *gin.Context, code int, message string, data any, meta dto.Meta) {
	c.JSON(code, dto.SuccessResponse{Message: message, Data: data, Meta: &meta})
}

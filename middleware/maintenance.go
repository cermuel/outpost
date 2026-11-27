package middleware

import (
	"net/http"

	"github.com/cermuel/outpost/dto"
	"github.com/gin-gonic/gin"
)

type MaintenanceOptions struct {
	Maintaining  bool
	Message      string
	AllowedPaths []string
}

func Maintenance(options MaintenanceOptions) gin.HandlerFunc {
	if !options.Maintaining {
		return func(c *gin.Context) {}
	}

	message := options.Message
	if message == "" {
		message = "Currently Maintaining, please check back later"
	}

	allowed := make(map[string]bool, len(options.AllowedPaths))

	for _, path := range options.AllowedPaths {
		allowed[path] = true
	}

	return func(c *gin.Context) {
		if allowed[c.Request.URL.Path] {
			return
		}
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, dto.ErrorResponse{Error: message})
	}
}

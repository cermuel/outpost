package middleware

import (
	"net/http"
	"strings"

	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func Auth(tokenService *services.TokenService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bearer := c.GetHeader("Authorization")

		token, found := strings.CutPrefix(bearer, "Bearer ")

		if !found || token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, dto.ErrorResponse{Error: "Unauthenticated"})
			return
		} else {
			identity, err := tokenService.ParseAccess(token)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, dto.ErrorResponse{Error: "Invalid or Expired Token"})
				return
			}
			c.Set("user", identity)

		}
	}
}

func GetUser(c *gin.Context) services.Identity {
	return c.MustGet("user").(services.Identity)
}

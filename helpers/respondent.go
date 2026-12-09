package helpers

import (
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

const maxUserAgent = 300

func ClientIP(c *gin.Context) string {
	if ip := c.GetHeader("CF-Connecting-IP"); ip != "" {
		return ip
	}
	return c.ClientIP()
}

func UserAgent(c *gin.Context) string {
	ua := c.GetHeader("User-Agent")
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	return ua
}

func RespondentKey(c *gin.Context) string {
	return services.HashToken(ClientIP(c) + "|" + UserAgent(c))
}

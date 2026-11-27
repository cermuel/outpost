package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

func SlowRequest(duration time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		elapsed := time.Since(start)
		if elapsed > duration {
			log.Printf("Request with ID: %s and pathname %s is slow based on the treshold duration set", GetRequestID(c), c.Request.URL.Path)
		}
	}
}

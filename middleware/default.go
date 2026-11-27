package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

type HandlerFunc func(*gin.Context)

func Timing() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()
		c.Next()

		log.Printf("%s %s took %s", c.Request.Method, c.Request.URL.Path, time.Since(start))
	}
}

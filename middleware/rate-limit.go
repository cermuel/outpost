package middleware

import (
	"log"

	"github.com/cermuel/outpost/cache"
	"github.com/cermuel/outpost/helpers"
	"github.com/gin-gonic/gin"
)

func RateLimit(limiter *cache.RateLimiter, rule cache.RateLimit) gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, retryAfter, err := limiter.Hit(c.Request.Context(), rule, helpers.RateLimitKey(c))
		if err != nil {
			log.Printf("%s", err)
			return
		}
		if !allowed {
			helpers.RespondRateLimited(c, "Too many requests, Please try again later", retryAfter)
		}
	}
}

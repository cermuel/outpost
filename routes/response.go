package routes

import (
	"time"

	"github.com/cermuel/outpost/cache"
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

var (
	createLimit = cache.RateLimit{Name: "response-create", Limit: 300, Window: 10 * time.Minute}
	saveLimit   = cache.RateLimit{Name: "response-save", Limit: 3000, Window: 10 * time.Minute}
	submitLimit = cache.RateLimit{Name: "response-submit", Limit: 100, Window: 10 * time.Minute}
	uploadLimit = cache.RateLimit{Name: "response-upload", Limit: 200, Window: 10 * time.Minute}
)

func ResponseRoutes(c *gin.Engine, controller *controllers.ResponseController, tokenService *services.TokenService, limiter *cache.RateLimiter) {
	route := c.Group("/api/v1")

	public := route.Group("/public")
	public.POST("/forms/:public_id/responses", middleware.RateLimit(limiter, createLimit), controller.CreateResponse)
	public.PATCH("/responses/:id", middleware.RateLimit(limiter, saveLimit), controller.UpdateResponse)
	public.POST("/responses/:id/submit", middleware.RateLimit(limiter, submitLimit), controller.SubmitResponse)
	public.POST("/responses/:id/files", middleware.RateLimit(limiter, uploadLimit), controller.UploadFile)
	public.DELETE("/responses/:id/files/:file_id", middleware.RateLimit(limiter, saveLimit), controller.DeleteFile)

	route.POST("/forms/:id/export", middleware.Auth(tokenService), controller.ExportResponses)

	responses := route.Group("/responses", middleware.Auth(tokenService))
	responses.GET("", controller.GetResponses)
	responses.POST("/delete", controller.DeleteResponses)
	responses.GET("/:id", controller.GetResponse)
	responses.DELETE("/:id", controller.DeleteResponse)
}

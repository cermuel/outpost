package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func ResponseRoutes(c *gin.Engine, controller *controllers.ResponseController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")

	public := route.Group("/public")
	public.POST("/forms/:public_id/responses", controller.CreateResponse)
	public.PATCH("/responses/:id", controller.UpdateResponse)
	public.POST("/responses/:id/submit", controller.SubmitResponse)
	public.POST("/responses/:id/files", controller.UploadFile)
	public.DELETE("/responses/:id/files/:file_id", controller.DeleteFile)

	route.POST("/forms/:id/export", middleware.Auth(tokenService), controller.ExportResponses)

	responses := route.Group("/responses", middleware.Auth(tokenService))
	responses.GET("", controller.GetResponses)
	responses.POST("/delete", controller.DeleteResponses)
	responses.GET("/:id", controller.GetResponse)
	responses.DELETE("/:id", controller.DeleteResponse)
}

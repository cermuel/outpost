package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func ImportRoutes(c *gin.Engine, controller *controllers.ImportController, tokenService *services.TokenService) {
	forms := c.Group("/api/v1/forms", middleware.Auth(tokenService))
	forms.POST("/import/preview", controller.PreviewForm)
	forms.POST("/import", controller.ImportForm)
	forms.POST("/:id/import/preview", controller.PreviewResponses)
	forms.POST("/:id/import", controller.ImportResponses)
	forms.GET("/:id/imports", controller.GetImports)
	forms.DELETE("/:id/imports/:import_id", controller.UndoImport)
}

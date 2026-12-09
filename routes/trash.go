package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func TrashRoutes(c *gin.Engine, controller *controllers.TrashController, tokenService *services.TokenService) {
	trash := c.Group("/api/v1/trash", middleware.Auth(tokenService))

	trash.GET("/forms", controller.GetTrashedForms)
	trash.POST("/forms/restore", controller.RestoreAllForms)
	trash.POST("/forms/:id/restore", controller.RestoreForm)
	trash.DELETE("/forms", controller.PurgeAllForms)
	trash.DELETE("/forms/:id", controller.PurgeForm)

	trash.GET("/responses", controller.GetTrashedResponses)
	trash.POST("/responses/restore", controller.RestoreAllResponses)
	trash.POST("/responses/:id/restore", controller.RestoreResponse)
	trash.DELETE("/responses", controller.PurgeAllResponses)
	trash.DELETE("/responses/:id", controller.PurgeResponse)

	trash.GET("/automations", controller.GetTrashedAutomations)
	trash.POST("/automations/restore", controller.RestoreAllAutomations)
	trash.POST("/automations/:id/restore", controller.RestoreAutomation)
	trash.DELETE("/automations", controller.PurgeAllAutomations)
	trash.DELETE("/automations/:id", controller.PurgeAutomation)
}

package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func WorkspaceRoutes(c *gin.Engine, controller *controllers.WorkspaceController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")
	workspace := route.Group("/workspaces")

	workspace.Use(middleware.Auth(tokenService))

	workspace.GET("", controller.GetMyWorkspaces)
	workspace.PATCH("/:id", controller.Update)
	workspace.PATCH("/:id/logo", controller.UploadLogo)
	workspace.DELETE("/:id/logo", controller.RemoveLogo)
	workspace.GET("/current", controller.GetCurrentWorkspace)
	workspace.POST("/slug", controller.GenerateWorkspaceSlug)
	workspace.POST("/slug/check", controller.WorkspaceSlugAvailability)
	workspace.POST("/switch", controller.SwitchWorkspace)
	workspace.POST("", controller.CreateWorkspace)

}

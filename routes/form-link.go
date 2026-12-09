package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func FormLinkRoutes(c *gin.Engine, controller *controllers.FormLinkController, tokenService *services.TokenService) {
	links := c.Group("/api/v1/forms/:id/links", middleware.Auth(tokenService))
	links.GET("", controller.GetLinks)
	links.POST("", controller.CreateLink)
	links.PATCH("/:link_id", controller.UpdateLink)
	links.DELETE("/:link_id", controller.DeleteLink)
}

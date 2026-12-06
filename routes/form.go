package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func FormRoutes(c *gin.Engine, controller *controllers.FormController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")

	route.GET("/public/forms/:public_id", controller.GetPublicForm)

	forms := route.Group("/forms", middleware.Auth(tokenService))
	forms.GET("", controller.GetForms)
	forms.POST("", controller.CreateForm)
	forms.GET("/trash", controller.GetDeletedForms)
	forms.GET("/:id", controller.GetForm)
	forms.PATCH("/:id", controller.UpdateForm)
	forms.PATCH("/:id/settings", controller.UpdateFormSettings)
	forms.POST("/:id/publish", controller.PublishForm)
	forms.DELETE("/:id", controller.DeleteForm)
	forms.POST("/:id/restore", controller.RestoreForm)
	forms.GET("/:id/insights", controller.GetAnalytics)
}

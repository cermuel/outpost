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

	route.POST("/public/forms/:public_id/unlock", controller.UnlockForm)

	forms := route.Group("/forms", middleware.Auth(tokenService))
	forms.GET("", controller.GetForms)
	forms.POST("", controller.CreateForm)
	forms.GET("/:id", controller.GetForm)
	forms.PATCH("/:id", controller.UpdateForm)
	forms.PATCH("/:id/settings", controller.UpdateFormSettings)
	forms.PATCH("/:id/password", controller.UpdateFormPassword)
	forms.POST("/:id/publish", controller.PublishForm)
	forms.DELETE("/:id", controller.DeleteForm)
	forms.GET("/:id/insights", controller.GetAnalytics)
	forms.GET("/:id/versions", controller.GetFormVersions)
}

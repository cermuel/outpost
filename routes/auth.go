package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/gin-gonic/gin"
)

func AuthRoutes(c *gin.Engine, controller *controllers.AuthController) {
	route := c.Group("/api/v1")
	auth := route.Group("/auth")

	auth.POST("/", controller.Login)
	auth.POST("/register", controller.Register)
	auth.POST("/refresh", controller.Refresh)
	auth.POST("/logout", controller.Logout)
	auth.POST("/forgot-password", controller.ForgotPassword)
	auth.POST("/reset-password", controller.ResetPassword)
}

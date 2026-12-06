package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func AuthRoutes(c *gin.Engine, controller *controllers.AuthController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")
	auth := route.Group("/auth")

	auth.POST("/", controller.Login)
	auth.POST("/code/request", controller.RequestOTP)
	auth.POST("/code/login", controller.LoginWithOTP)
	auth.POST("/register", controller.Register)
	auth.POST("/refresh", controller.Refresh)
	auth.POST("/logout", controller.Logout)
	auth.POST("/forgot-password", controller.ForgotPassword)
	auth.POST("/reset-password", controller.ResetPassword)

	auth.GET("/profile", middleware.Auth(tokenService), controller.Profile)
}

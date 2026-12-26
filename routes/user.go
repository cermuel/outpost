package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func UserRoutes(c *gin.Engine, controller *controllers.UserController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")
	user := route.Group("/users")

	user.Use(middleware.Auth(tokenService))

	user.PATCH("/profile", controller.UpdateProfile)
	user.POST("/avatar", controller.UploadAvatar)
	user.POST("/email", controller.InitiateUpdateEmail)
	user.POST("/email/confirm", controller.ConfirmUpdateEmail)
	user.POST("/password", controller.ChangePassword)
}

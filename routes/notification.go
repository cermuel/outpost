package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func NotificationRoutes(c *gin.Engine, controller *controllers.NotificationController, tokenService *services.TokenService) {
	notifications := c.Group("/api/v1/notifications", middleware.Auth(tokenService))

	notifications.GET("", controller.GetNotifications)
	notifications.GET("/unread-count", controller.GetUnreadCount)
	notifications.POST("/read-all", controller.ReadAllNotifications)
	notifications.PATCH("/:id/read", controller.ReadNotification)

	notifications.GET("/preferences", controller.GetPreferences)
	notifications.PUT("/preferences", controller.UpdatePreferences)
	notifications.DELETE("/preferences", controller.ResetFormPreferences)
}

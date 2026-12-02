package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func MemberRoutes(c *gin.Engine, controller *controllers.MemberController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")

	route.GET("/invites/details", controller.GetInvite)

	auth := middleware.Auth(tokenService)

	members := route.Group("/members", auth)
	members.GET("", controller.GetMembers)
	members.PATCH("/:user_id", controller.UpdateMemberRole)
	members.DELETE("/:user_id", controller.RemoveMember)

	invites := route.Group("/invites", auth)
	invites.GET("", controller.GetInvites)
	invites.POST("", controller.InviteMember)
	invites.POST("/accept", controller.AcceptInvite)
	invites.DELETE("/:id", controller.CancelInvite)
}

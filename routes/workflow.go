package routes

import (
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
)

func WorkflowRoutes(c *gin.Engine, controller *controllers.WorkflowController, tokenService *services.TokenService) {
	route := c.Group("/api/v1")

	// Form param must be :id to share the wildcard with /forms/:id routes.
	workflows := route.Group("/forms/:id/workflows", middleware.Auth(tokenService))
	workflows.GET("", controller.ListWorkflow)
	workflows.POST("", controller.CreateWorkflow)
	workflows.GET("/:workflow_id", controller.GetWorkflow)
	workflows.PATCH("/:workflow_id", controller.UpdateWorkflow)
	workflows.POST("/:workflow_id/publish", controller.PublishWorkflow)
	workflows.DELETE("/:workflow_id", controller.DeleteWorkflow)

	workflows.GET("/:workflow_id/runs", controller.ListWorkflowRuns)
	workflows.GET("/:workflow_id/runs/:run_id", controller.GetWorkflowRun)
	workflows.POST("/:workflow_id/runs/:run_id/retry", controller.RetryWorkflowRun)
}

package main

import (
	"strings"
	"time"

	"github.com/cermuel/outpost/api"
	"github.com/cermuel/outpost/cache"
	"github.com/cermuel/outpost/config"
	"github.com/cermuel/outpost/controllers"
	"github.com/cermuel/outpost/handlers"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/routes"
	"github.com/cermuel/outpost/services"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"
	"github.com/zishang520/socket.io/servers/socket/v3"
)

func NewRouter(env config.Config, pool *pgxpool.Pool, redisClient *redis.Client, resend *mail.ResendMailer, jobClient *river.Client[pgx.Tx], io *socket.Server, tokenService *services.TokenService) *gin.Engine {
	router := gin.New()

	router.Use(gin.Logger(),
		gin.Recovery(),
		middleware.RequestID(),
		middleware.SlowRequest(time.Second*env.Maintenance.SlowCutoff),
		middleware.Timing(),
		middleware.CORS(env.Cors.Origins),
		middleware.Maintenance(middleware.MaintenanceOptions{
			Maintaining:  env.Maintenance.Mode,
			AllowedPaths: []string{"/health", "/live"},
			Message:      "Currently in maintenance mode",
		}))

	health := handlers.NewHealthHandler(pool, redisClient)

	router.GET("/health", health.Ready)
	router.GET("/live", health.Live)

	{
		router.GET("/socket.io/*any", gin.WrapH(io.ServeHandler(nil)))

		cloudinary := api.NewCloudinary(env.Cloudinary.CloudName, env.Cloudinary.APIKey, env.Cloudinary.APISecret)
		turnstile := api.NewTurnstile(env.Turnstile.SecretKey)
		formAccess := services.NewFormAccess(env.Auth.JWTSecret)
		limiter := cache.NewRateLimiter(redisClient)

		userRepo := repositories.NewUserRepository(pool)
		workspaceRepo := repositories.NewWorkspaceRepository(pool)
		memberRepo := repositories.NewMemberRepository(pool)
		refreshRepo := repositories.NewRefreshTokenRepo(pool)
		formRepo := repositories.NewFormRepository(pool, redisClient)
		responseRepo := repositories.NewResponseRepository(pool)
		workflowRepo := repositories.NewWorkflowRepository(pool)

		responseFileRepo := repositories.NewResponseFileRepository(pool)
		formLinkRepo := repositories.NewFormLinkRepository(pool)

		responseController := controllers.NewResponseController(formRepo, responseRepo, responseFileRepo, cloudinary, jobClient, formAccess, turnstile)
		userController := controllers.NewAuthController(userRepo, refreshRepo, tokenService, resend, jobClient, strings.TrimRight(env.App.FrontendUrl, "/"), env.App.OTPSecret)
		accountController := controllers.NewUserController(userRepo, refreshRepo, env.App.OTPSecret, jobClient, userController, cloudinary)
		workspaceController := controllers.NewWorkspaceController(userRepo, workspaceRepo, memberRepo, refreshRepo, tokenService, resend, jobClient, strings.TrimRight(env.App.FrontendUrl, "/"), userController, cloudinary)
		memberController := controllers.NewMemberController(workspaceRepo, memberRepo, refreshRepo, tokenService, resend, jobClient, env.App.FrontendUrl, userController, cloudinary)
		formController := controllers.NewFormController(formRepo, workspaceRepo, responseRepo, formAccess, limiter, turnstile)
		formLinkController := controllers.NewFormLinkController(formLinkRepo)
		workflowRunRepo := repositories.NewWorkflowRunRepository(pool)
		workflowController := controllers.NewWorkflowController(formRepo, workflowRepo, workflowRunRepo, jobClient)
		importController := controllers.NewImportController(repositories.NewResponseImportRepository(pool), formRepo, workspaceRepo)
		trashController := controllers.NewTrashController(formRepo, responseRepo, workflowRepo, workspaceRepo)

		notificationController := controllers.NewNotificationController(repositories.NewNotificationRepository(pool))

		routes.FormRoutes(router, formController, tokenService)
		routes.ImportRoutes(router, importController, tokenService)
		routes.FormLinkRoutes(router, formLinkController, tokenService)
		routes.AuthRoutes(router, userController, tokenService)
		routes.UserRoutes(router, accountController, tokenService)
		routes.WorkspaceRoutes(router, workspaceController, tokenService)
		routes.MemberRoutes(router, memberController, tokenService)
		routes.ResponseRoutes(router, responseController, tokenService, limiter)
		routes.WorkflowRoutes(router, workflowController, tokenService)
		routes.TrashRoutes(router, trashController, tokenService)
		routes.NotificationRoutes(router, notificationController, tokenService)
	}

	return router
}

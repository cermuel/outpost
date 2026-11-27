package main

import (
	"time"

	"github.com/cermuel/outpost/config"
	"github.com/cermuel/outpost/handlers"
	"github.com/cermuel/outpost/middleware"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func NewRouter(env config.Config, pool *pgxpool.Pool, redisClient *redis.Client) *gin.Engine {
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

	return router
}

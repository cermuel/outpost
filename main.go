package main

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/cermuel/outpost/config"
	"github.com/cermuel/outpost/mail"
	"github.com/cermuel/outpost/repositories"
	"github.com/cermuel/outpost/services"
	"github.com/cermuel/outpost/validation"
)

func main() {
	env, envErr := config.Load()
	validation.Setup()

	if envErr != nil {
		log.Fatal(envErr)
	}

	pool, dbErr := NewDatabase(env)
	if dbErr != nil {
		log.Fatal(dbErr)
	}
	redisClient, redisErr := NewRedisClient(env.Database.Redis)
	if redisErr != nil {
		log.Fatal(redisErr)
	}

	runRepo := repositories.NewWorkflowRunRepository(pool)
	tokenService := services.NewTokenService(env.Auth.JWTSecret)
	io := NewSocketServer(env.Cors.Origins, tokenService)
	resend := mail.NewResendMailer(env.Mail.ResendApiKey, env.Mail.From)
	jobClient, jobErr := NewJobClient(pool, resend, redisClient, runRepo, strings.TrimRight(env.App.FrontendUrl, "/"), io)
	if jobErr != nil {
		log.Fatal(jobErr.Error())
	}
	defer StopJobClient(jobClient)
	router := NewRouter(env, pool, redisClient, resend, jobClient, io, tokenService)
	server := NewServer(router, env.App.Port)

	log.Println("starting server on", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

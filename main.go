package main

import (
	"errors"
	"log"
	"net/http"

	"github.com/cermuel/outpost/config"
)

func main() {
	env, envErr := config.Load()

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
	router := NewRouter(env, pool, redisClient)
	server := NewServer(router, env.App.Port)

	log.Println("starting server on", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

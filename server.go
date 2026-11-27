package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func NewServer(router *gin.Engine, port string) *http.Server {
	server := &http.Server{
		Handler:           router,
		Addr:              ":" + port,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		ReadHeaderTimeout: 8 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return server
}

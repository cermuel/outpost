package main

import (
	"log"

	"github.com/cermuel/outpost/realtime"
	"github.com/cermuel/outpost/services"
	"github.com/zishang520/socket.io/servers/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"
)

func NewSocketServer(origins []string, tokenService *services.TokenService) *socket.Server {
	options := socket.DefaultServerOptions()
	allowed := []any{}
	for _, origin := range origins {
		allowed = append(allowed, origin)
	}
	options.SetCors(&types.Cors{Origin: allowed})

	server := socket.NewServer(nil, options)

	server.Use(func(client *socket.Socket, next func(*socket.ExtendedError)) {
		token, _ := client.Handshake().Auth["token"].(string)

		identity, err := tokenService.ParseAccess(token)
		if err != nil {
			next(socket.NewExtendedError("Unauthenticated", nil))
			return
		}

		client.SetData(identity)

		next(nil)
	})
	server.On("connection", func(args ...any) {
		client := args[0].(*socket.Socket)
		identity := client.Data().(services.Identity)

		client.Join(realtime.UserRoom(identity.UserID))
		log.Println("New connection:", client.Id())
	})

	return server

}

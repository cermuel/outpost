package realtime

import (
	"uuid"

	"github.com/zishang520/socket.io/servers/socket/v3"
)

func UserRoom(userID uuid.UUID) socket.Room {
	return socket.Room("user:" + userID.String())
}

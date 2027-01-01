package realtime

import (
	"log"

	"github.com/cermuel/outpost/model"
	"github.com/zishang520/socket.io/servers/socket/v3"
)

const NotificationEvent = "notification"

func EmitNotifications(io *socket.Server, notifications []model.Notification) {
	for _, n := range notifications {
		if err := io.To(UserRoom(n.UserID)).Emit(NotificationEvent, n); err != nil {
			log.Printf("Error emitting notification %s: %s", n.ID, err)
		}
	}
}

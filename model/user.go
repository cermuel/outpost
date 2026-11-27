package model

import (
	"time"
	"uuid"
)

type User struct {
	ID        uuid.UUID `db:"id"`
	Email     string    `db:"email"`
	Name      string    `db:"name"`
	Password  string    `db:"password"`
	AvatarUrl *string   `db:"avatar_url"`
	CreatedAt time.Time `db:"created_at"`
}

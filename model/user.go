package model

import (
	"time"
	"uuid"
)

type User struct {
	ID                  uuid.UUID  `db:"id" json:"id"`
	Email               string     `db:"email" json:"email"`
	Name                string     `db:"name" json:"name"`
	Password            string     `db:"password" json:"-"`
	AvatarUrl           *string    `db:"avatar_url" json:"avatar_url"`
	CreatedAt           time.Time  `db:"created_at" json:"created_at"`
	ResetToken          *string    `db:"reset_token" json:"-"`
	ResetTokenExpiresAt *time.Time `db:"reset_token_expires_at" json:"-"`
	EmailVerifiedAt     *time.Time `db:"email_verified_at" json:"email_verified_at"`
	OTPCode             *string    `db:"otp_code" json:"otp_code"`
	OTPExpiresAt        *time.Time `db:"otp_expires_at" json:"otp_expires_at"`
	OTPAttempts         int        `db:"otp_attempts" json:"-"`
}

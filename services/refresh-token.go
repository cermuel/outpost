package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

const RefreshTokenTTL = time.Hour * 24 * 30
const ResetTokenTTL = time.Minute * 10
const OTPTTL = time.Minute * 10
const OTPMaxAttempts = 5

func NewRefreshToken() (raw, hash string) {
	b := make([]byte, 32)
	rand.Read(b)
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashRefresh(raw)
}

func HashRefresh(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

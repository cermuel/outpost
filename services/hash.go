package services

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"

	"golang.org/x/crypto/bcrypt"
)

func GenerateToken() (string, error) {
	b := make([]byte, 32)

	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func GenerateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generating otp: %w", err)
	}

	return fmt.Sprintf("%06d", n.Int64()), nil
}

func HashOTP(secret []byte, otp string) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(otp))
	return hex.EncodeToString(h.Sum(nil))
}

func CompareOTP(secret []byte, hashed, otp string) bool {
	return subtle.ConstantTimeCompare([]byte(hashed), []byte(HashOTP(secret, otp))) == 1
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func CompareToken(hashed string, token string) bool {
	return subtle.ConstantTimeCompare([]byte(hashed), []byte(HashToken(token))) == 1
}

const cost = 12

func HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), cost)

	if err != nil {
		return "", fmt.Errorf("Error hashing password: %w", err)
	}

	return string(hashed), nil
}

func ComparePassword(hashed string, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hashed), []byte(password)) == nil

}

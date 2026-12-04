package helpers

import "crypto/rand"

const publicIdAlphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func NewPublicId() string {
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = publicIdAlphabet[int(b[i])%len(publicIdAlphabet)]
	}
	return string(b)
}

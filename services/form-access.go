package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"
)

const formAccessTTL = 24 * time.Hour

type FormAccess struct {
	secret []byte
}

func NewFormAccess(secret string) *FormAccess {
	return &FormAccess{secret: []byte(secret)}
}

func (a *FormAccess) Issue(formId uuid.UUID, passwordHash string) (string, time.Time) {
	expiresAt := time.Now().Add(formAccessTTL)
	expiry := strconv.FormatInt(expiresAt.Unix(), 10)
	return expiry + "." + a.sign(formId, passwordHash, expiry), expiresAt
}

func (a *FormAccess) Valid(token string, formId uuid.UUID, passwordHash string) bool {
	expiry, signature, found := strings.Cut(token, ".")
	if !found {
		return false
	}
	expiresAt, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil || time.Now().Unix() >= expiresAt {
		return false
	}
	return hmac.Equal([]byte(signature), []byte(a.sign(formId, passwordHash, expiry)))
}

func (a *FormAccess) sign(formId uuid.UUID, passwordHash, expiry string) string {
	mac := hmac.New(sha256.New, a.secret)
	fmt.Fprintf(mac, "form-access|%s|%s|%s", formId, passwordHash, expiry)
	return hex.EncodeToString(mac.Sum(nil))
}

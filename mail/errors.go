package mail

import (
	"fmt"
	"net/http"
)

type SendError struct {
	Status int
	Body   string
}

func (e *SendError) Error() string {
	return fmt.Sprintf("Resend error returned %d: %s", e.Status, e.Body)
}

func (e *SendError) Permanent() bool {
	return e.Status >= 400 && e.Status < 500 && e.Status != http.StatusTooManyRequests
}

package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type ApiError struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func retryAfter(h http.Header) time.Duration {
	for _, name := range []string{"Retry-After", "X-Ttl"} {
		if secs, err := strconv.Atoi(h.Get(name)); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 0
}

func (e *ApiError) Error() string {
	return fmt.Sprintf("Api returned error with status %d and message %s", e.Status, e.Message)
}

func (e *ApiError) Temporary() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= 500
}

var ErrPrivateIP = errors.New("Private or reserved IP")

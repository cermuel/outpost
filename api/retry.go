package api

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/url"
	"time"
)

func retryable(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var apiErr *ApiError
	if errors.As(err, &apiErr) {
		return apiErr.Temporary()
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

func WithRetry[T any](ctx context.Context, attempts int, call func() (T, error)) (T, error) {
	var zero T
	var err error
	for attempt := 0; attempt < attempts; attempt++ {
		var result T
		if result, err = call(); err == nil {
			return result, nil
		}
		if !retryable(ctx, err) || attempt == attempts-1 {
			break
		}

		wait := backoff(attempt, err)
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < wait {
			break
		}
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-time.After(wait):
		}
	}
	return zero, err
}

func backoff(attempt int, err error) time.Duration {
	var apiErr *ApiError
	if errors.As(err, &apiErr) && apiErr.RetryAfter > 0 {
		return apiErr.RetryAfter
	}
	base := 200 * time.Millisecond << attempt
	return base/2 + time.Duration(rand.Int64N(int64(base/2)))
}

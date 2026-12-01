package helpers

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func Retry(ctx context.Context, attempts int, delay time.Duration, fn func() error) error {
	var err error

	for i := range attempts {
		if err = fn(); err == nil {
			return nil
		}

		if i == attempts-1 {
			break
		}

		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(delay):
		}

		delay *= 2
	}

	return fmt.Errorf("failed after %d attempts: %w", attempts, err)
}

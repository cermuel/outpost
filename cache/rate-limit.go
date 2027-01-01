package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var hitScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return {count, redis.call('PTTL', KEYS[1])}
`)

var releaseScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then
	redis.call('DECR', KEYS[1])
end
return 0
`)

type RateLimit struct {
	Name   string
	Limit  int64
	Window time.Duration
}

type RateLimiter struct {
	client *redis.Client
}

func NewRateLimiter(client *redis.Client) *RateLimiter {
	return &RateLimiter{client: client}
}

func (l *RateLimiter) Hit(ctx context.Context, rule RateLimit, id string) (bool, time.Duration, error) {
	result, err := hitScript.Run(ctx, l.client, []string{rule.key(id)}, rule.Window.Milliseconds()).Int64Slice()
	if err != nil {
		return true, 0, fmt.Errorf("Error checking rate limit: %w", err)
	}
	return result[0] <= rule.Limit, time.Duration(result[1]) * time.Millisecond, nil
}

func (l *RateLimiter) Release(ctx context.Context, rule RateLimit, id string) error {
	return releaseScript.Run(ctx, l.client, []string{rule.key(id)}).Err()
}

func (r RateLimit) key(id string) string {
	return "rate-limit-" + r.Name + "-" + id
}

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewRedisClient(url string) (*redis.Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*15)
	defer cancel()

	parseUrl, parseErr := redis.ParseURL(url)
	if parseErr != nil {
		return nil, fmt.Errorf("Error parsing DB url: %w", parseErr)
	}

	client := redis.NewClient(parseUrl)

	err := client.Ping(ctx).Err()

	if err != nil {
		return nil, fmt.Errorf("Error pinging redis: %s", err)
	}

	return client, nil

}

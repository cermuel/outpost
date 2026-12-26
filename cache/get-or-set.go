package cache

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func GetOrSet[T any](client *redis.Client, parent context.Context, key string, ttl time.Duration, getFunc func() (T, error)) (T, error) {
	var zero T

	cached, cachedErr := client.Get(parent, key).Bytes()

	if errors.Is(cachedErr, redis.Nil) {
		val, err := getFunc()
		if err != nil {
			return zero, err
		}
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(val); err != nil {
			log.Printf("Error setting data in cache: %s", err)
		}
		client.Set(parent, key, buf.Bytes(), ttl)
		log.Printf("Cache miss for %s", key)
		return val, nil
	}
	if cachedErr != nil {
		log.Printf("Cache miss due to redis error for %s", key)
		return zero, cachedErr
	}

	var data T
	err := gob.NewDecoder(bytes.NewReader(cached)).Decode(&data)
	if err != nil {
		return zero, err
	}

	log.Printf("Cache hit for %s", key)
	return data, nil
}

func Delete(client *redis.Client, parent context.Context, key string) error {
	log.Printf("Cache delete for %s", key)
	return client.Del(parent, key).Err()
}

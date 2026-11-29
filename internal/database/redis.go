package database

import "github.com/redis/go-redis/v9"

func NewRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:                  "localhost:6380",
		ContextTimeoutEnabled: true,
	})
}

package services

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const cacheTimeout = 300 * time.Millisecond

type CacheService struct {
	Redis *redis.Client
}

func NewCacheService(redisClient *redis.Client) *CacheService {
	return &CacheService{
		Redis: redisClient,
	}
}

func (c *CacheService) Set(
	ctx context.Context,
	key string,
	value string,
) error {
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	return c.Redis.Set(
		ctx,
		key,
		value,
		5*time.Minute,
	).Err()
}

func (c *CacheService) Get(
	ctx context.Context,
	key string,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	return c.Redis.Get(
		ctx,
		key,
	).Result()
}

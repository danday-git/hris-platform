package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/redis/go-redis/v9"
)

// Redis wraps a go-redis client with health check and lifecycle management.
type Redis struct {
	Client *redis.Client
}

// NewRedis initializes and verifies a Redis connection pool.
func NewRedis(ctx context.Context, cfg config.RedisConfig) (*Redis, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		PoolSize:     cfg.PoolSize,
	})

	pingCtx, cancel := context.WithTimeout(ctx, cfg.DialTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis (%s): %w", cfg.Addr, err)
	}

	return &Redis{Client: client}, nil
}

// HealthCheck verifies Redis reachability.
func (r *Redis) HealthCheck(ctx context.Context) error {
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return r.Client.Ping(checkCtx).Err()
}

// Close releases Redis connections gracefully.
func (r *Redis) Close() error {
	if r == nil || r.Client == nil {
		return nil
	}
	return r.Client.Close()
}

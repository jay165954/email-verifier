package queue

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrRedisUnavailable is returned when connection to Redis cannot be established or is broken
	ErrRedisUnavailable = errors.New("redis server is unreachable or unavailable")
	// ErrKeyNotFound is returned when a requested key does not exist
	ErrKeyNotFound = errors.New("redis key not found")
	// ErrNilReply is returned when Redis returns a nil bulk string (e.g. BLPop timeout or non-existent key)
	ErrNilReply = errors.New("redis nil reply")
	// ErrJobNotFound is returned when a job ID cannot be located in the queue data store
	ErrJobNotFound = errors.New("job not found in queue")
)

// RedisClient defines the contract for Redis commands utilized by the job queue engine
type RedisClient interface {
	Ping(ctx context.Context) error
	IsConnected() bool
	Close() error
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, val string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) (int64, error)
	RPush(ctx context.Context, key string, values ...string) (int64, error)
	LPop(ctx context.Context, key string) (string, error)
	BLPop(ctx context.Context, timeout time.Duration, keys ...string) (string, string, error)
	ZAdd(ctx context.Context, key string, score float64, member string) error
	ZRangeByScore(ctx context.Context, key string, min, max float64, offset, count int64) ([]string, error)
	ZRem(ctx context.Context, key string, members ...string) (int64, error)
	HSet(ctx context.Context, key string, fields map[string]string) error
	HGet(ctx context.Context, key, field string) (string, error)
	HGetAll(ctx context.Context, key string) (map[string]string, error)
	HDel(ctx context.Context, key string, fields ...string) (int64, error)
	Keys(ctx context.Context, pattern string) ([]string, error)
}

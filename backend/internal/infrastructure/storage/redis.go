package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

type memoryItem struct {
	value   string
	expires time.Time
}

// RedisCache implements cache operations using Redis with thread-safe in-memory fallback
type RedisCache struct {
	client     *redis.Client
	mu         sync.RWMutex
	memoryMap  map[string]memoryItem
	isFallback bool
}

// Config holds Redis connection configuration
type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
}

// NewRedisCache creates a new Redis cache instance
func NewRedisCache(cfg RedisConfig) (*RedisCache, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", cfg.Host, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisCache{
		client:    rdb,
		memoryMap: make(map[string]memoryItem),
	}, nil
}

// NewRedisCacheWithFallback creates a Redis cache instance, falling back to in-memory if Redis is offline
func NewRedisCacheWithFallback(cfg RedisConfig) *RedisCache {
	cache, err := NewRedisCache(cfg)
	if err == nil {
		return cache
	}

	return &RedisCache{
		client:     nil,
		memoryMap:  make(map[string]memoryItem),
		isFallback: true,
	}
}

// IsFallback returns whether the cache is operating in in-memory fallback mode
func (r *RedisCache) IsFallback() bool {
	return r.isFallback || r.client == nil
}

// GetClient returns underlying redis client if connected
func (r *RedisCache) GetClient() *redis.Client {
	return r.client
}

// Set stores a value in Redis with TTL
func (r *RedisCache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to marshal value: %w", err)
	}

	return r.SetString(ctx, key, string(data), ttl)
}

// Get retrieves a value from Redis
func (r *RedisCache) Get(ctx context.Context, key string) (any, error) {
	str, err := r.GetString(ctx, key)
	if err != nil {
		return nil, err
	}

	var value any
	if err := json.Unmarshal([]byte(str), &value); err != nil {
		return nil, fmt.Errorf("failed to unmarshal value: %w", err)
	}

	return value, nil
}

// Delete removes a key from Redis
func (r *RedisCache) Delete(ctx context.Context, key string) error {
	if r.client != nil {
		if err := r.client.Del(ctx, key).Err(); err == nil {
			return nil
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.memoryMap, key)
	return nil
}

// Exists checks if a key exists in Redis
func (r *RedisCache) Exists(ctx context.Context, key string) (bool, error) {
	if r.client != nil {
		result, err := r.client.Exists(ctx, key).Result()
		if err == nil {
			return result > 0, nil
		}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.memoryMap[key]
	if !ok {
		return false, nil
	}
	if !item.expires.IsZero() && time.Now().After(item.expires) {
		return false, nil
	}
	return true, nil
}

// SetString stores a string value in Redis
func (r *RedisCache) SetString(ctx context.Context, key, value string, ttl time.Duration) error {
	if r.client != nil {
		if err := r.client.Set(ctx, key, value, ttl).Err(); err == nil {
			return nil
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	var expires time.Time
	if ttl > 0 {
		expires = time.Now().Add(ttl)
	}
	r.memoryMap[key] = memoryItem{
		value:   value,
		expires: expires,
	}
	return nil
}

// GetString retrieves a string value from Redis
func (r *RedisCache) GetString(ctx context.Context, key string) (string, error) {
	if r.client != nil {
		val, err := r.client.Get(ctx, key).Result()
		if err == nil {
			return val, nil
		}
		if err == redis.Nil {
			return "", fmt.Errorf("key not found")
		}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.memoryMap[key]
	if !ok {
		return "", fmt.Errorf("key not found")
	}
	if !item.expires.IsZero() && time.Now().After(item.expires) {
		return "", fmt.Errorf("key not found")
	}
	return item.value, nil
}

// Keys returns all keys matching a pattern
func (r *RedisCache) Keys(ctx context.Context, pattern string) ([]string, error) {
	if r.client != nil {
		keys, err := r.client.Keys(ctx, pattern).Result()
		if err == nil {
			return keys, nil
		}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	var matched []string
	now := time.Now()
	for k, item := range r.memoryMap {
		if !item.expires.IsZero() && now.After(item.expires) {
			continue
		}
		if pattern == "*" || pattern == "" {
			matched = append(matched, k)
		} else if match, _ := filepath.Match(pattern, k); match {
			matched = append(matched, k)
		}
	}
	return matched, nil
}

// Increment increments a numeric value in Redis
func (r *RedisCache) Increment(ctx context.Context, key string) (int64, error) {
	if r.client != nil {
		val, err := r.client.Incr(ctx, key).Result()
		if err == nil {
			return val, nil
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	var current int64 = 0
	if item, ok := r.memoryMap[key]; ok {
		fmt.Sscanf(item.value, "%d", &current)
	}
	current++
	r.memoryMap[key] = memoryItem{
		value: fmt.Sprintf("%d", current),
	}
	return current, nil
}

// SetWithExpiration sets a key with expiration in seconds
func (r *RedisCache) SetWithExpiration(ctx context.Context, key string, value any, expiration int) error {
	return r.Set(ctx, key, value, time.Duration(expiration)*time.Second)
}

// GetDefaultRedisConfig returns default Redis configuration
func GetDefaultRedisConfig() RedisConfig {
	return RedisConfig{
		Host:     "localhost",
		Port:     "6379",
		Password: "",
		DB:       0,
	}
}

// Close closes the Redis connection
func (r *RedisCache) Close() error {
	if r.client != nil {
		return r.client.Close()
	}
	return nil
}

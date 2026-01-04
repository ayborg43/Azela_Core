package ratelimit

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// RateLimiter defines the interface for rate limiting
type RateLimiter interface {
	Allow(projectID uuid.UUID, endpoint string) (bool, error)
	GetRateLimitInfo(projectID uuid.UUID, endpoint string) (*RateLimitInfo, error)
}

// RedisRateLimiter implements rate limiting using Redis
type RedisRateLimiter struct {
	redisClient *redis.Client
	defaultLimit rate.Limit // requests per second
	defaultBurst int        // burst capacity
}

// MemoryRateLimiter implements rate limiting using in-memory storage
type MemoryRateLimiter struct {
	limiterMap map[string]*rate.Limiter
	mutex      sync.RWMutex
	defaultLimit rate.Limit // requests per second
	defaultBurst int        // burst capacity
}

// RateLimitInfo contains information about rate limiting
type RateLimitInfo struct {
	Limit     int           `json:"limit"`
	Remaining int           `json:"remaining"`
	Reset     time.Time     `json:"reset"`
	Window    time.Duration `json:"window"`
}

// NewRedisRateLimiter creates a new Redis-based rate limiter
func NewRedisRateLimiter(redisAddr string, defaultLimit rate.Limit, defaultBurst int) (*RedisRateLimiter, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})

	// Test connection
	_, err := rdb.Ping(context.Background()).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %v", err)
	}

	return &RedisRateLimiter{
		redisClient: rdb,
		defaultLimit: defaultLimit,
		defaultBurst: defaultBurst,
	}, nil
}

// NewMemoryRateLimiter creates a new in-memory rate limiter
func NewMemoryRateLimiter(defaultLimit rate.Limit, defaultBurst int) *MemoryRateLimiter {
	return &MemoryRateLimiter{
		limiterMap: make(map[string]*rate.Limiter),
		defaultLimit: defaultLimit,
		defaultBurst: defaultBurst,
	}
}

// Allow checks if a request is allowed based on rate limits
func (rl *MemoryRateLimiter) Allow(projectID uuid.UUID, endpoint string) (bool, error) {
	key := rl.generateKey(projectID, endpoint)
	
	rl.mutex.Lock()
	defer rl.mutex.Unlock()
	
	// Get or create limiter for this key
	limiter, exists := rl.limiterMap[key]
	if !exists {
		limiter = rate.NewLimiter(rl.defaultLimit, rl.defaultBurst)
		rl.limiterMap[key] = limiter
	}
	
	return limiter.Allow(), nil
}

// GetRateLimitInfo gets rate limit information for a project and endpoint
func (rl *MemoryRateLimiter) GetRateLimitInfo(projectID uuid.UUID, endpoint string) (*RateLimitInfo, error) {
	key := rl.generateKey(projectID, endpoint)
	
	rl.mutex.RLock()
	limiter, exists := rl.limiterMap[key]
	rl.mutex.RUnlock()
	
	if !exists {
		// Create a new limiter if it doesn't exist
		rl.mutex.Lock()
		limiter = rate.NewLimiter(rl.defaultLimit, rl.defaultBurst)
		rl.limiterMap[key] = limiter
		rl.mutex.Unlock()
	}
	
	// For memory limiter, we can't get exact remaining counts
	// So we'll return default values
	return &RateLimitInfo{
		Limit:     int(rl.defaultLimit),
		Remaining: rl.defaultBurst, // This is an approximation
		Reset:     time.Now().Add(time.Second), // Reset in 1 second
		Window:    time.Second,
	}, nil
}

// generateKey generates a unique key for rate limiting
func (rl *MemoryRateLimiter) generateKey(projectID uuid.UUID, endpoint string) string {
	return fmt.Sprintf("%s:%s", projectID.String(), endpoint)
}

// Allow checks if a request is allowed based on rate limits using Redis
func (rl *RedisRateLimiter) Allow(projectID uuid.UUID, endpoint string) (bool, error) {
	key := rl.generateKey(projectID, endpoint)
	window := time.Second // 1-second window for rate limiting
	
	// Lua script for atomic rate limiting
	script := `
		local key = KEYS[1]
		local limit = tonumber(ARGV[1])
		local window = tonumber(ARGV[2])
		
		local current = redis.call("GET", key)
		if not current then
			redis.call("SET", key, 1)
			redis.call("EXPIRE", key, window)
			return {1, limit - 1, window}
		else
			current = tonumber(current)
			if current < limit then
				redis.call("INCR", key)
				return {1, limit - current - 1, window}
			else
				local ttl = redis.call("TTL", key)
				return {0, 0, ttl}
			end
		end
	`
	
	result, err := rl.redisClient.Eval(context.Background(), script, []string{key}, 
		rl.defaultBurst, int(window.Seconds())).Result()
	if err != nil {
		return false, fmt.Errorf("failed to evaluate rate limit script: %v", err)
	}
	
	// Parse the result
	if resultSlice, ok := result.([]interface{}); ok && len(resultSlice) >= 3 {
		allowed := resultSlice[0].(int64) == 1
		return allowed, nil
	}
	
	return false, fmt.Errorf("unexpected result from rate limit script")
}

// GetRateLimitInfo gets rate limit information for a project and endpoint using Redis
func (rl *RedisRateLimiter) GetRateLimitInfo(projectID uuid.UUID, endpoint string) (*RateLimitInfo, error) {
	key := rl.generateKey(projectID, endpoint)
	
	// Get current count
	count, err := rl.redisClient.Get(context.Background(), key).Int64()
	if err != nil && err != redis.Nil {
		return nil, fmt.Errorf("failed to get rate limit info: %v", err)
	}
	
	// Get TTL (time to live)
	ttl, err := rl.redisClient.TTL(context.Background(), key).Result()
	if err != nil && err != redis.Nil {
		return nil, fmt.Errorf("failed to get TTL for rate limit: %v", err)
	}
	
	if err == redis.Nil {
		// Key doesn't exist, meaning no requests have been made recently
		count = 0
		ttl = time.Second // Default window
	}
	
	return &RateLimitInfo{
		Limit:     rl.defaultBurst,
		Remaining: rl.defaultBurst - int(count),
		Reset:     time.Now().Add(ttl),
		Window:    time.Second,
	}, nil
}

// generateKey generates a unique key for rate limiting
func (rl *RedisRateLimiter) generateKey(projectID uuid.UUID, endpoint string) string {
	return fmt.Sprintf("ratelimit:%s:%s", projectID.String(), endpoint)
}

// Close closes the rate limiter resources
func (rl *RedisRateLimiter) Close() error {
	return rl.redisClient.Close()
}

// Close closes the rate limiter resources
func (rl *MemoryRateLimiter) Close() error {
	// Nothing to close for memory limiter
	return nil
}
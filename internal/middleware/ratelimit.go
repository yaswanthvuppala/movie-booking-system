package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const defaultRateLimitRedisTimeout = time.Second

// slidingWindowScript enforces an atomic sliding-window rate limit using a Redis sorted set.
// KEYS[1] = rate limit key
// ARGV[1] = current timestamp in milliseconds
// ARGV[2] = window duration in milliseconds
// ARGV[3] = max requests allowed in window
// ARGV[4] = unique member identifier for this request
var slidingWindowScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local windowMs = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]

redis.call('ZREMRANGEBYSCORE', key, '-inf', now - windowMs)
local count = redis.call('ZCARD', key)
if count >= limit then
	local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
	local retryMs = windowMs
	if oldest[2] ~= nil then
		retryMs = math.max(1, math.ceil(tonumber(oldest[2]) + windowMs - now))
	end
	return {0, 0, retryMs}
end

redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, windowMs)
return {1, limit - count - 1, 0}
`)

// RateLimitDecision represents the result of a rate-limit evaluation.
type RateLimitDecision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
}

// RateLimitStore checks and records request attempts for a given rate-limit key.
type RateLimitStore interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (RateLimitDecision, error)
}

// RedisRateLimitStore implements RateLimitStore using an atomic Redis Lua sliding window.
type RedisRateLimitStore struct {
	rdb *redis.Client
	seq uint64
}

// NewRedisRateLimitStore creates a Redis-backed sliding-window rate-limit store.
func NewRedisRateLimitStore(rdb *redis.Client) *RedisRateLimitStore {
	return &RedisRateLimitStore{rdb: rdb}
}

func (s *RedisRateLimitStore) Allow(
	ctx context.Context,
	key string,
	limit int,
	window time.Duration,
) (RateLimitDecision, error) {
	if s == nil || s.rdb == nil {
		return RateLimitDecision{}, errors.New("redis client is nil")
	}
	if limit <= 0 || window <= 0 {
		return RateLimitDecision{Allowed: true, Limit: limit, Remaining: limit}, nil
	}

	windowMs := window.Milliseconds()
	if windowMs < 1 {
		windowMs = 1
	}

	nowMs := time.Now().UnixMilli()
	seq := atomic.AddUint64(&s.seq, 1)
	member := fmt.Sprintf("%d-%d", nowMs, seq)

	res, err := slidingWindowScript.Run(ctx, s.rdb, []string{key}, nowMs, windowMs, limit, member).Int64Slice()
	if err != nil {
		return RateLimitDecision{}, fmt.Errorf("execute rate limit script: %w", err)
	}
	if len(res) != 3 {
		return RateLimitDecision{}, fmt.Errorf("unexpected rate limit script result length: %d", len(res))
	}

	allowed := res[0] == 1
	remaining := int(res[1])
	if remaining < 0 {
		remaining = 0
	}
	retryAfter := time.Duration(res[2]) * time.Millisecond

	return RateLimitDecision{
		Allowed:    allowed,
		Limit:      limit,
		Remaining:  remaining,
		RetryAfter: retryAfter,
	}, nil
}

// RateLimit enforces a sliding-window rate limit backed by Redis, failing open if Redis is unavailable.
func RateLimit(
	rdb *redis.Client,
	scope string,
	limit int,
	window time.Duration,
) func(http.Handler) http.Handler {
	return RateLimitWithStore(NewRedisRateLimitStore(rdb), scope, limit, window)
}

// RateLimitWithStore enforces a sliding-window rate limit using the provided RateLimitStore.
func RateLimitWithStore(
	store RateLimitStore,
	scope string,
	limit int,
	window time.Duration,
) func(http.Handler) http.Handler {
	cleanScope := strings.TrimSpace(scope)
	if cleanScope == "" {
		cleanScope = "default"
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limit <= 0 || window <= 0 {
				next.ServeHTTP(w, r)
				return
			}

			key := buildRateLimitKey(cleanScope, r)
			if store == nil {
				slog.Warn("rate limiter store is nil; failing open", "key", key)
				next.ServeHTTP(w, r)
				return
			}

			redisCtx, cancel := context.WithTimeout(r.Context(), defaultRateLimitRedisTimeout)
			decision, err := store.Allow(redisCtx, key, limit, window)
			cancel()

			if err != nil {
				slog.Warn("rate limiter error; failing open", "key", key, "error", err)
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(decision.Limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(max(0, decision.Remaining)))

			if !decision.Allowed {
				retrySeconds := int(math.Ceil(decision.RetryAfter.Seconds()))
				if retrySeconds < 1 {
					retrySeconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
				writeMiddlewareError(w, http.StatusTooManyRequests, "rate limit exceeded, please try again later")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func buildRateLimitKey(scope string, r *http.Request) string {
	if userID, ok := GetUserID(r.Context()); ok && userID != uuid.Nil {
		return fmt.Sprintf("ratelimit:%s:user:%s", scope, userID.String())
	}
	return fmt.Sprintf("ratelimit:%s:ip:%s", scope, extractClientIP(r))
}

func extractClientIP(r *http.Request) string {
	return ExtractClientIP(r)
}

// ExtractClientIP extracts the caller IP address, honoring X-Forwarded-For and X-Real-IP headers.
func ExtractClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if ip := net.ParseIP(first); ip != nil {
			return ip.String()
		}
	}

	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := net.ParseIP(xri); ip != nil {
			return ip.String()
		}
	}

	rawAddr := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(rawAddr); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
		if host != "" {
			return host
		}
	}

	if ip := net.ParseIP(rawAddr); ip != nil {
		return ip.String()
	}
	if rawAddr != "" {
		return rawAddr
	}
	return "unknown"
}

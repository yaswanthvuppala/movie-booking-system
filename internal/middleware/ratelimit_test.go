package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

type memoryRateLimitStore struct {
	mu      sync.Mutex
	counts  map[string]int
	keys    []string
	failErr error
}

func newMemoryRateLimitStore() *memoryRateLimitStore {
	return &memoryRateLimitStore{counts: make(map[string]int)}
}

func (m *memoryRateLimitStore) Allow(
	_ context.Context,
	key string,
	limit int,
	window time.Duration,
) (RateLimitDecision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.keys = append(m.keys, key)
	if m.failErr != nil {
		return RateLimitDecision{}, m.failErr
	}

	cnt := m.counts[key]
	if cnt >= limit {
		return RateLimitDecision{
			Allowed:    false,
			Limit:      limit,
			Remaining:  0,
			RetryAfter: window,
		}, nil
	}

	m.counts[key] = cnt + 1
	return RateLimitDecision{
		Allowed:   true,
		Limit:     limit,
		Remaining: limit - (cnt + 1),
	}, nil
}

func TestRateLimit_KeyingByUserIDAndClientIP(t *testing.T) {
	store := newMemoryRateLimitStore()
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	bookingsMW := RateLimitWithStore(store, "bookings", 5, time.Minute)(okHandler)
	seatsMW := RateLimitWithStore(store, "shows_seats", 60, time.Minute)(okHandler)

	// 1. Authenticated request uses userID key.
	userID := uuid.New()
	reqAuth := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
	reqAuth.RemoteAddr = "203.0.113.10:43210"
	reqAuth = reqAuth.WithContext(context.WithValue(reqAuth.Context(), userIDKey, userID))
	recAuth := httptest.NewRecorder()
	bookingsMW.ServeHTTP(recAuth, reqAuth)

	if recAuth.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", recAuth.Code)
	}
	if store.keys[0] != "ratelimit:bookings:user:"+userID.String() {
		t.Fatalf("expected user-keyed bucket, got %q", store.keys[0])
	}

	// 2. Unauthenticated request falls back to X-Forwarded-For, X-Real-IP, then RemoteAddr.
	reqXFF := httptest.NewRequest(http.MethodGet, "/api/v1/shows/123/seats", nil)
	reqXFF.Header.Set("X-Forwarded-For", "198.51.100.25, 10.0.0.1")
	reqXFF.RemoteAddr = "127.0.0.1:9999"
	seatsMW.ServeHTTP(httptest.NewRecorder(), reqXFF)
	if store.keys[1] != "ratelimit:shows_seats:ip:198.51.100.25" {
		t.Fatalf("expected XFF IP key, got %q", store.keys[1])
	}

	reqRemote := httptest.NewRequest(http.MethodGet, "/api/v1/shows/123/seats", nil)
	reqRemote.RemoteAddr = "192.0.2.44:51234"
	seatsMW.ServeHTTP(httptest.NewRecorder(), reqRemote)
	if store.keys[2] != "ratelimit:shows_seats:ip:192.0.2.44" {
		t.Fatalf("expected RemoteAddr IP key, got %q", store.keys[2])
	}
}

func TestRateLimit_EnforcesLimitAndSetsRetryAfter(t *testing.T) {
	store := newMemoryRateLimitStore()
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	handler := RateLimitWithStore(store, "bookings", 5, 45*time.Second)(okHandler)

	userID := uuid.New()
	for i := 1; i <= 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
		req = req.WithContext(context.WithValue(req.Context(), userIDKey, userID))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("request %d: expected 201 Created, got %d", i, rec.Code)
		}
		if got := rec.Header().Get("X-RateLimit-Limit"); got != "5" {
			t.Fatalf("request %d: expected X-RateLimit-Limit=5, got %q", i, got)
		}
		if got := rec.Header().Get("X-RateLimit-Remaining"); got != strconv.Itoa(5-i) {
			t.Fatalf("request %d: expected X-RateLimit-Remaining=%d, got %q", i, 5-i, got)
		}
	}

	// 6th request exceeds the limit and receives 429 + Retry-After.
	req6 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
	req6 = req6.WithContext(context.WithValue(req6.Context(), userIDKey, userID))
	rec6 := httptest.NewRecorder()
	handler.ServeHTTP(rec6, req6)

	if rec6.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d", rec6.Code)
	}
	if got := rec6.Header().Get("Retry-After"); got != "45" {
		t.Fatalf("expected Retry-After=45, got %q", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec6.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal 429 body: %v", err)
	}
	if body["error"] == "" {
		t.Fatalf("expected non-empty JSON error message in 429 body")
	}

	// A different scope for the same user should not be blocked.
	otherScope := RateLimitWithStore(store, "shows_seats", 60, time.Minute)(okHandler)
	reqOther := httptest.NewRequest(http.MethodGet, "/api/v1/shows/abc/seats", nil)
	reqOther = reqOther.WithContext(context.WithValue(reqOther.Context(), userIDKey, userID))
	recOther := httptest.NewRecorder()
	otherScope.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusCreated {
		t.Fatalf("expected independent scope to succeed, got %d", recOther.Code)
	}
}

func TestRateLimit_FailOpenOnNilOrError(t *testing.T) {
	var buf bytes.Buffer
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() {
		slog.SetDefault(origLogger)
	})

	nextCalled := 0
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled++
		w.WriteHeader(http.StatusOK)
	})

	// 1. Nil *redis.Client fails open with warning log.
	nilMW := RateLimit(nil, "bookings", 5, time.Minute)(okHandler)
	rec1 := httptest.NewRecorder()
	nilMW.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil))
	if rec1.Code != http.StatusOK || nextCalled != 1 {
		t.Fatalf("expected nil redis to fail open with 200 OK, got status=%d called=%d", rec1.Code, nextCalled)
	}

	// 2. Store error fails open with warning log.
	store := newMemoryRateLimitStore()
	store.failErr = errors.New("redis connection refused")
	errMW := RateLimitWithStore(store, "shows_seats", 60, time.Minute)(okHandler)
	rec2 := httptest.NewRecorder()
	errMW.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/shows/1/seats", nil))
	if rec2.Code != http.StatusOK || nextCalled != 2 {
		t.Fatalf("expected store error to fail open with 200 OK, got status=%d called=%d", rec2.Code, nextCalled)
	}

	logged := buf.String()
	if !strings.Contains(logged, "rate limiter error") || !strings.Contains(logged, "failing open") {
		t.Fatalf("expected fail-open warning log, got %q", logged)
	}
}

func openMiddlewareTestRedis(t *testing.T) *redis.Client {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping Redis rate limiter integration test in short mode")
	}

	_ = godotenv.Load("../../.env")
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6380"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		t.Skipf("skipping Redis rate limiter test; Redis unavailable at %s: %v", addr, err)
	}

	t.Cleanup(func() {
		_ = rdb.Close()
	})
	return rdb
}

func TestRateLimit_RedisSlidingWindowAndRecovery(t *testing.T) {
	rdb := openMiddlewareTestRedis(t)

	scope := "test_rl_" + uuid.NewString()[:8]
	userID := uuid.New()
	redisKey := "ratelimit:" + scope + ":user:" + userID.String()
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), redisKey).Err()
	})

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RateLimit(rdb, scope, 3, time.Second)(okHandler)

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
		req = req.WithContext(context.WithValue(req.Context(), userIDKey, userID))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %d: expected 200 OK, got %d", i+1, rec.Code)
		}
	}

	// 4th attempt within 1s window must return 429 with Retry-After >= 1.
	req4 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
	req4 = req4.WithContext(context.WithValue(req4.Context(), userIDKey, userID))
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 4: expected 429 Too Many Requests, got %d", rec4.Code)
	}
	retryAfter, err := strconv.Atoi(rec4.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Fatalf("expected Retry-After >= 1, got %q (err=%v)", rec4.Header().Get("Retry-After"), err)
	}

	// Wait for the 1s sliding window to expire and confirm traffic recovers.
	time.Sleep(1100 * time.Millisecond)

	req5 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
	req5 = req5.WithContext(context.WithValue(req5.Context(), userIDKey, userID))
	rec5 := httptest.NewRecorder()
	handler.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusOK {
		t.Fatalf("after window expiry: expected 200 OK, got %d", rec5.Code)
	}
}

func TestRateLimit_RedisConcurrentBurst(t *testing.T) {
	rdb := openMiddlewareTestRedis(t)

	scope := "test_burst_" + uuid.NewString()[:8]
	userID := uuid.New()
	redisKey := "ratelimit:" + scope + ":user:" + userID.String()
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), redisKey).Err()
	})

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := RateLimit(rdb, scope, 5, 10*time.Second)(okHandler)

	const total = 20
	var allowedCount int32
	var rejectedCount int32
	startCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(total)

	for i := 0; i < total; i++ {
		go func() {
			defer wg.Done()
			<-startCh

			req := httptest.NewRequest(http.MethodPost, "/api/v1/bookings", nil)
			req = req.WithContext(context.WithValue(req.Context(), userIDKey, userID))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			switch rec.Code {
			case http.StatusOK:
				atomic.AddInt32(&allowedCount, 1)
			case http.StatusTooManyRequests:
				atomic.AddInt32(&rejectedCount, 1)
			default:
				t.Errorf("unexpected status code %d", rec.Code)
			}
		}()
	}

	close(startCh)
	wg.Wait()

	if got := atomic.LoadInt32(&allowedCount); got != 5 {
		t.Fatalf("expected exactly 5 allowed requests, got %d", got)
	}
	if got := atomic.LoadInt32(&rejectedCount); got != 15 {
		t.Fatalf("expected exactly 15 rejected requests, got %d", got)
	}
}

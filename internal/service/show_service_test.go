package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

type stubShowRepo struct {
	seats []domain.ShowSeat
	err   error
	calls atomic.Int32
}

func (r *stubShowRepo) CreateShow(context.Context, domain.CreateShowRequest) (*domain.Show, error) {
	return nil, errors.New("not implemented")
}

func (r *stubShowRepo) ListShowsByMovie(context.Context, uuid.UUID, string) ([]domain.ShowDetails, error) {
	return nil, errors.New("not implemented")
}

func (r *stubShowRepo) ListSeatsByShow(_ context.Context, showID uuid.UUID) ([]domain.ShowSeat, error) {
	r.calls.Add(1)
	if r.err != nil {
		return nil, r.err
	}
	out := make([]domain.ShowSeat, len(r.seats))
	copy(out, r.seats)
	for i := range out {
		out[i].ShowID = showID
	}
	return out, nil
}

func sampleShowSeats(showID uuid.UUID) []domain.ShowSeat {
	return []domain.ShowSeat{
		{
			ID:         uuid.New(),
			ShowID:     showID,
			SeatID:     uuid.New(),
			RowLabel:   "A",
			SeatNumber: 1,
			SeatType:   "regular",
			Status:     "available",
			Price:      250,
		},
		{
			ID:         uuid.New(),
			ShowID:     showID,
			SeatID:     uuid.New(),
			RowLabel:   "A",
			SeatNumber: 2,
			SeatType:   "premium",
			Status:     "held",
			Price:      350,
		},
	}
}

func TestShowServiceGetSeatMap_FallbackWhenRedisNil(t *testing.T) {
	showID := uuid.New()
	repo := &stubShowRepo{seats: sampleShowSeats(showID)}
	svc := NewShowService(repo, nil)

	seats, err := svc.GetSeatMap(context.Background(), showID)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(seats) != 2 {
		t.Fatalf("expected 2 seats, got %d", len(seats))
	}
	if got := repo.calls.Load(); got != 1 {
		t.Fatalf("expected 1 repo call, got %d", got)
	}
}

func TestShowServiceGetSeatMap_FallbackWhenRedisUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to allocate closed port: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr:         closedAddr,
		DialTimeout:  200 * time.Millisecond,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
	})
	defer rdb.Close()

	showID := uuid.New()
	repo := &stubShowRepo{seats: sampleShowSeats(showID)}
	svc := NewShowService(repo, rdb)

	seats, err := svc.GetSeatMap(context.Background(), showID)
	if err != nil {
		t.Fatalf("expected graceful fallback without error, got %v", err)
	}
	if len(seats) != 2 {
		t.Fatalf("expected 2 seats, got %d", len(seats))
	}
	if got := repo.calls.Load(); got != 1 {
		t.Fatalf("expected 1 repo call, got %d", got)
	}
}

type slowShowRepo struct {
	stubShowRepo
	delay time.Duration
}

func (r *slowShowRepo) ListSeatsByShow(ctx context.Context, showID uuid.UUID) ([]domain.ShowSeat, error) {
	time.Sleep(r.delay)
	return r.stubShowRepo.ListSeatsByShow(ctx, showID)
}

func TestShowServiceGetSeatMap_SingleflightCoalescesConcurrentMisses(t *testing.T) {
	showID := uuid.New()
	repo := &slowShowRepo{
		stubShowRepo: stubShowRepo{seats: sampleShowSeats(showID)},
		delay:        40 * time.Millisecond,
	}
	svc := NewShowService(repo, nil)

	const callers = 50
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(callers)
	errs := make(chan error, callers)

	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			<-start
			seats, err := svc.GetSeatMap(context.Background(), showID)
			if err != nil {
				errs <- err
				return
			}
			if len(seats) != 2 {
				errs <- fmt.Errorf("expected 2 seats, got %d", len(seats))
			}
		}()
	}

	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("unexpected GetSeatMap error: %v", err)
	}
	if got := repo.calls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce %d concurrent misses into 1 repo call, got %d", callers, got)
	}
}

func TestShowServiceGetSeatMap_CacheAsideAndTTL(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Redis integration test in short mode")
	}

	_ = godotenv.Load("../../.env")
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6380"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         redisAddr,
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
	})
	defer rdb.Close()

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("skipping Redis cache test; Redis unavailable at %s: %v", redisAddr, err)
	}

	showID := uuid.New()
	cacheKey := fmt.Sprintf("seatmap:%s", showID.String())
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), cacheKey).Err()
	})

	repo := &stubShowRepo{seats: sampleShowSeats(showID)}
	svc := NewShowService(repo, rdb)

	// 1. Cache miss -> queries PostgreSQL and populates Redis with 2s TTL.
	seats1, err := svc.GetSeatMap(ctx, showID)
	if err != nil {
		t.Fatalf("first GetSeatMap failed: %v", err)
	}
	if len(seats1) != 2 || repo.calls.Load() != 1 {
		t.Fatalf("expected 2 seats and 1 repo call, got %d seats and %d calls", len(seats1), repo.calls.Load())
	}

	ttl, err := rdb.TTL(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("failed to check Redis TTL: %v", err)
	}
	if ttl <= 0 || ttl > 2*time.Second {
		t.Fatalf("expected TTL in (0, 2s], got %v", ttl)
	}

	// 2. Cache hit -> served from Redis without hitting repo.
	seats2, err := svc.GetSeatMap(ctx, showID)
	if err != nil {
		t.Fatalf("second GetSeatMap failed: %v", err)
	}
	if len(seats2) != 2 || repo.calls.Load() != 1 {
		t.Fatalf("expected cache hit (repo calls == 1), got %d calls", repo.calls.Load())
	}

	// 3. Wait for 2-second TTL expiration -> queries PostgreSQL again.
	time.Sleep(2200 * time.Millisecond)

	seats3, err := svc.GetSeatMap(ctx, showID)
	if err != nil {
		t.Fatalf("third GetSeatMap after TTL failed: %v", err)
	}
	if len(seats3) != 2 || repo.calls.Load() != 2 {
		t.Fatalf("expected cache miss after TTL (repo calls == 2), got %d calls", repo.calls.Load())
	}
}

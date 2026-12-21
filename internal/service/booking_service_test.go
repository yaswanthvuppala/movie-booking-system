package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

type stubBookingRepo struct {
	holdBooking    *domain.Booking
	holdErr        error
	confirmBooking *domain.Booking
	confirmErr     error
	cancelBooking  *domain.Booking
	cancelErr      error
	holdCalls      int
	confirmCalls   int
	cancelCalls    int
}

func (r *stubBookingRepo) HoldSeats(_ context.Context, userID, showID uuid.UUID, seatIDs []uuid.UUID) (*domain.Booking, error) {
	r.holdCalls++
	if r.holdErr != nil {
		return nil, r.holdErr
	}
	if r.holdBooking != nil {
		return r.holdBooking, nil
	}
	return &domain.Booking{
		ID:      uuid.New(),
		UserID:  userID,
		ShowID:  showID,
		SeatIDs: seatIDs,
		Status:  domain.BookingStatusPending,
	}, nil
}

func (r *stubBookingRepo) ConfirmBooking(_ context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	r.confirmCalls++
	if r.confirmErr != nil {
		return nil, r.confirmErr
	}
	return r.confirmBooking, nil
}

func (r *stubBookingRepo) CancelBooking(_ context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	r.cancelCalls++
	if r.cancelErr != nil {
		return nil, r.cancelErr
	}
	return r.cancelBooking, nil
}

func (r *stubBookingRepo) GetBookingByID(context.Context, uuid.UUID, uuid.UUID) (*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (r *stubBookingRepo) ListBookingsByUser(context.Context, uuid.UUID) ([]domain.Booking, error) {
	return nil, errors.New("not implemented")
}

type stubSeatLockProvider struct {
	lockResult  bool
	lockErr     error
	holdsResult bool
	holdsErr    error
	unlockErr   error

	lockCalls   int
	unlockCalls int
	lastTTL     time.Duration
	lastSeats   []uuid.UUID
}

func (l *stubSeatLockProvider) LockAll(_ context.Context, _ uuid.UUID, seatIDs []uuid.UUID, _ uuid.UUID, ttl time.Duration) (bool, error) {
	l.lockCalls++
	l.lastTTL = ttl
	l.lastSeats = seatIDs
	return l.lockResult, l.lockErr
}

func (l *stubSeatLockProvider) HoldsAll(context.Context, uuid.UUID, []uuid.UUID, uuid.UUID) (bool, error) {
	return l.holdsResult, l.holdsErr
}

func (l *stubSeatLockProvider) UnlockAll(_ context.Context, _ uuid.UUID, seatIDs []uuid.UUID, _ uuid.UUID) error {
	l.unlockCalls++
	l.lastSeats = seatIDs
	return l.unlockErr
}

func TestBookingService_HoldSeatsShortCircuitsWhenLocked(t *testing.T) {
	repo := &stubBookingRepo{}
	locker := &stubSeatLockProvider{lockResult: false}
	svc := NewBookingService(repo, locker, nil)

	_, err := svc.HoldSeats(context.Background(), uuid.New(), uuid.New(), []uuid.UUID{uuid.New()})
	if !errors.Is(err, domain.ErrSeatsUnavailable) {
		t.Fatalf("expected ErrSeatsUnavailable, got %v", err)
	}
	if locker.lockCalls != 1 {
		t.Fatalf("expected 1 LockAll call, got %d", locker.lockCalls)
	}
	if locker.lastTTL != 5*time.Minute {
		t.Fatalf("expected 5m TTL, got %v", locker.lastTTL)
	}
	if repo.holdCalls != 0 {
		t.Fatalf("expected 0 repo calls when Redis lock failed, got %d", repo.holdCalls)
	}
}

func TestBookingService_HoldSeatsCompensatesOnDBError(t *testing.T) {
	dbErr := errors.New("db write failure")
	repo := &stubBookingRepo{holdErr: dbErr}
	locker := &stubSeatLockProvider{lockResult: true}
	svc := NewBookingService(repo, locker, nil)

	_, err := svc.HoldSeats(context.Background(), uuid.New(), uuid.New(), []uuid.UUID{uuid.New()})
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected dbErr, got %v", err)
	}
	if locker.unlockCalls != 1 {
		t.Fatalf("expected compensating UnlockAll call, got %d", locker.unlockCalls)
	}
}

func TestBookingService_HoldSeatsFallsBackWhenRedisErrors(t *testing.T) {
	repo := &stubBookingRepo{}
	locker := &stubSeatLockProvider{lockErr: errors.New("redis connection refused")}
	svc := NewBookingService(repo, locker, nil)

	booking, err := svc.HoldSeats(context.Background(), uuid.New(), uuid.New(), []uuid.UUID{uuid.New()})
	if err != nil {
		t.Fatalf("expected fallback to PostgreSQL to succeed, got %v", err)
	}
	if booking == nil || repo.holdCalls != 1 {
		t.Fatalf("expected repo HoldSeats to be called once")
	}
	if locker.unlockCalls != 0 {
		t.Fatalf("expected no UnlockAll when lock was not acquired, got %d", locker.unlockCalls)
	}
}

func TestBookingService_ConfirmAndCancelUnlockSeats(t *testing.T) {
	userID := uuid.New()
	showID := uuid.New()
	bookingID := uuid.New()
	seats := []uuid.UUID{uuid.New(), uuid.New()}

	repo := &stubBookingRepo{
		confirmBooking: &domain.Booking{
			ID:      bookingID,
			UserID:  userID,
			ShowID:  showID,
			SeatIDs: seats,
			Status:  domain.BookingStatusConfirmed,
		},
		cancelBooking: &domain.Booking{
			ID:      bookingID,
			UserID:  userID,
			ShowID:  showID,
			SeatIDs: seats,
			Status:  domain.BookingStatusCancelled,
		},
	}
	locker := &stubSeatLockProvider{}
	svc := NewBookingService(repo, locker, nil)

	if _, err := svc.ConfirmBooking(context.Background(), userID, bookingID); err != nil {
		t.Fatalf("ConfirmBooking failed: %v", err)
	}
	if locker.unlockCalls != 1 || len(locker.lastSeats) != 2 {
		t.Fatalf("expected UnlockAll after ConfirmBooking, calls=%d seats=%d", locker.unlockCalls, len(locker.lastSeats))
	}

	if _, err := svc.CancelBooking(context.Background(), userID, bookingID); err != nil {
		t.Fatalf("CancelBooking failed: %v", err)
	}
	if locker.unlockCalls != 2 {
		t.Fatalf("expected UnlockAll after CancelBooking, calls=%d", locker.unlockCalls)
	}
}

func TestBookingService_CancelBookingRejectsStartedOrCompletedShow(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "completed show", err: domain.ErrBookingShowCompleted},
		{name: "started show", err: domain.ErrBookingShowStarted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubBookingRepo{cancelErr: tc.err}
			locker := &stubSeatLockProvider{}
			svc := NewBookingService(repo, locker, nil)

			_, err := svc.CancelBooking(context.Background(), uuid.New(), uuid.New())
			if !errors.Is(err, tc.err) {
				t.Fatalf("expected %v, got %v", tc.err, err)
			}
			if locker.unlockCalls != 0 {
				t.Fatalf("expected 0 UnlockAll calls on rejected cancel, got %d", locker.unlockCalls)
			}
		})
	}
}

func TestBookingService_PublishesSeatUpdateEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Redis Pub/Sub integration test in short mode")
	}

	_ = godotenv.Load("../../.env")
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6380"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         redisAddr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	})
	defer rdb.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("skipping Redis Pub/Sub test; Redis unavailable at %s: %v", redisAddr, err)
	}

	userID := uuid.New()
	showID := uuid.New()
	bookingID := uuid.New()
	seatIDs := []uuid.UUID{uuid.New(), uuid.New()}
	expiresAt := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Millisecond)
	cacheKey := seatMapCacheKey(showID)
	channel := SeatUpdatesChannel(showID)

	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), cacheKey).Err()
	})

	if err := rdb.Set(ctx, cacheKey, `[]`, time.Minute).Err(); err != nil {
		t.Fatalf("seed seatmap cache: %v", err)
	}

	pubsub := rdb.Subscribe(ctx, channel)
	defer func() {
		_ = pubsub.Unsubscribe(context.Background(), channel)
		_ = pubsub.Close()
	}()
	if _, err := pubsub.Receive(ctx); err != nil {
		t.Fatalf("subscribe ack failed: %v", err)
	}
	msgCh := pubsub.Channel()

	repo := &stubBookingRepo{
		holdBooking: &domain.Booking{
			ID:        bookingID,
			UserID:    userID,
			ShowID:    showID,
			SeatIDs:   seatIDs,
			Status:    domain.BookingStatusPending,
			ExpiresAt: &expiresAt,
		},
		confirmBooking: &domain.Booking{
			ID:      bookingID,
			UserID:  userID,
			ShowID:  showID,
			SeatIDs: seatIDs,
			Status:  domain.BookingStatusConfirmed,
		},
		cancelBooking: &domain.Booking{
			ID:      bookingID,
			UserID:  userID,
			ShowID:  showID,
			SeatIDs: seatIDs,
			Status:  domain.BookingStatusCancelled,
		},
	}
	svc := NewBookingService(repo, nil, rdb)

	steps := []struct {
		name       string
		run        func() error
		wantStatus string
		wantHeld   *time.Time
	}{
		{
			name: "HoldSeats",
			run: func() error {
				_, err := svc.HoldSeats(ctx, userID, showID, seatIDs)
				return err
			},
			wantStatus: "held",
			wantHeld:   &expiresAt,
		},
		{
			name: "ConfirmBooking",
			run: func() error {
				_, err := svc.ConfirmBooking(ctx, userID, bookingID)
				return err
			},
			wantStatus: "booked",
			wantHeld:   nil,
		},
		{
			name: "CancelBooking",
			run: func() error {
				_, err := svc.CancelBooking(ctx, userID, bookingID)
				return err
			},
			wantStatus: "available",
			wantHeld:   nil,
		},
	}

	for _, step := range steps {
		if err := step.run(); err != nil {
			t.Fatalf("%s failed: %v", step.name, err)
		}

		exists, err := rdb.Exists(ctx, cacheKey).Result()
		if err != nil {
			t.Fatalf("%s cache check failed: %v", step.name, err)
		}
		if exists != 0 {
			t.Fatalf("%s expected cache key %s to be deleted", step.name, cacheKey)
		}

		select {
		case msg := <-msgCh:
			var evt SeatUpdateEvent
			if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
				t.Fatalf("%s unmarshal event: %v", step.name, err)
			}
			if evt.ShowID != showID || evt.Status != step.wantStatus || len(evt.SeatIDs) != 2 || evt.Timestamp.IsZero() {
				t.Fatalf("%s unexpected event: %+v", step.name, evt)
			}
			if step.wantHeld == nil && evt.HeldUntil != nil {
				t.Fatalf("%s expected nil HeldUntil, got %v", step.name, evt.HeldUntil)
			}
			if step.wantHeld != nil && (evt.HeldUntil == nil || !evt.HeldUntil.Equal(*step.wantHeld)) {
				t.Fatalf("%s expected HeldUntil=%v, got %v", step.name, step.wantHeld, evt.HeldUntil)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s timed out waiting for Redis seat_update event", step.name)
		}
	}
}

func TestBookingService_PublishErrorDoesNotFailBooking(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to allocate closed port: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr:         closedAddr,
		DialTimeout:  150 * time.Millisecond,
		ReadTimeout:  150 * time.Millisecond,
		WriteTimeout: 150 * time.Millisecond,
	})
	defer rdb.Close()

	userID := uuid.New()
	showID := uuid.New()
	bookingID := uuid.New()
	seatIDs := []uuid.UUID{uuid.New()}
	expiresAt := time.Now().UTC().Add(5 * time.Minute)

	repo := &stubBookingRepo{
		holdBooking: &domain.Booking{
			ID:        bookingID,
			UserID:    userID,
			ShowID:    showID,
			SeatIDs:   seatIDs,
			Status:    domain.BookingStatusPending,
			ExpiresAt: &expiresAt,
		},
		confirmBooking: &domain.Booking{
			ID:      bookingID,
			UserID:  userID,
			ShowID:  showID,
			SeatIDs: seatIDs,
			Status:  domain.BookingStatusConfirmed,
		},
		cancelBooking: &domain.Booking{
			ID:      bookingID,
			UserID:  userID,
			ShowID:  showID,
			SeatIDs: seatIDs,
			Status:  domain.BookingStatusCancelled,
		},
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		svc := NewBookingService(repo, nil, rdb)
		if _, err := svc.HoldSeats(context.Background(), userID, showID, seatIDs); err != nil {
			t.Errorf("HoldSeats failed when Redis publish errored: %v", err)
		}
		if _, err := svc.ConfirmBooking(context.Background(), userID, bookingID); err != nil {
			t.Errorf("ConfirmBooking failed when Redis publish errored: %v", err)
		}
		if _, err := svc.CancelBooking(context.Background(), userID, bookingID); err != nil {
			t.Errorf("CancelBooking failed when Redis publish errored: %v", err)
		}
	}()
	wg.Wait()
}

func TestRedisSeatEventPublisher_RetriesAndDetachesContext(t *testing.T) {
	t.Run("retries with backoff on closed port without panicking", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("allocate closed port: %v", err)
		}
		closedAddr := ln.Addr().String()
		_ = ln.Close()

		rdb := redis.NewClient(&redis.Options{
			Addr:         closedAddr,
			DialTimeout:  50 * time.Millisecond,
			ReadTimeout:  50 * time.Millisecond,
			WriteTimeout: 50 * time.Millisecond,
		})
		defer rdb.Close()

		pub := &RedisSeatEventPublisher{
			rdb:         rdb,
			timeout:     2 * time.Second,
			maxAttempts: 2,
			backoff:     60 * time.Millisecond,
		}

		start := time.Now()
		pub.PublishSeatUpdate(context.Background(), uuid.New(), []uuid.UUID{uuid.New()}, "available", nil)
		elapsed := time.Since(start)
		if elapsed < 50*time.Millisecond {
			t.Fatalf("expected retry backoff before returning, elapsed=%v", elapsed)
		}
	})

	t.Run("publishes even when caller context is already canceled", func(t *testing.T) {
		if testing.Short() {
			t.Skip("skipping Redis detached-context test in short mode")
		}

		_ = godotenv.Load("../../.env")
		redisAddr := os.Getenv("REDIS_ADDR")
		if redisAddr == "" {
			redisAddr = "127.0.0.1:6380"
		}

		rdb := redis.NewClient(&redis.Options{
			Addr:         redisAddr,
			DialTimeout:  2 * time.Second,
			ReadTimeout:  1 * time.Second,
			WriteTimeout: 1 * time.Second,
		})
		defer rdb.Close()

		if err := rdb.Ping(context.Background()).Err(); err != nil {
			t.Skipf("skipping test; Redis unavailable at %s: %v", redisAddr, err)
		}

		showID := uuid.New()
		seatID := uuid.New()
		channel := SeatUpdatesChannel(showID)
		pubsub := rdb.Subscribe(context.Background(), channel)
		defer func() {
			_ = pubsub.Unsubscribe(context.Background(), channel)
			_ = pubsub.Close()
		}()
		if _, err := pubsub.Receive(context.Background()); err != nil {
			t.Fatalf("subscribe ack failed: %v", err)
		}
		msgCh := pubsub.Channel()

		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()

		NewRedisSeatEventPublisher(rdb).PublishSeatUpdate(canceledCtx, showID, []uuid.UUID{seatID}, "booked", nil)

		select {
		case msg := <-msgCh:
			var evt SeatUpdateEvent
			if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
				t.Fatalf("unmarshal event: %v", err)
			}
			if evt.ShowID != showID || evt.Status != "booked" || len(evt.SeatIDs) != 1 || evt.SeatIDs[0] != seatID {
				t.Fatalf("unexpected event: %+v", evt)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("expected seat update event even when caller context was canceled")
		}
	})
}

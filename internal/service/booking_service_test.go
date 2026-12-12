package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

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

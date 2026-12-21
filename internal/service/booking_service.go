package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

// SeatUpdateEvent is published to Redis Pub/Sub channel seat-updates:<showID>
// whenever a booking mutation changes seat state.
type SeatUpdateEvent struct {
	ShowID    uuid.UUID   `json:"show_id"`
	SeatIDs   []uuid.UUID `json:"seat_ids"`
	Status    string      `json:"status"`
	HeldUntil *time.Time  `json:"held_until,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

// SeatUpdatesChannel returns the Redis Pub/Sub channel name for a show's live seat updates.
func SeatUpdatesChannel(showID uuid.UUID) string {
	return fmt.Sprintf("seat-updates:%s", showID.String())
}

const seatHoldTTL = 5 * time.Minute

type BookingService struct {
	repo         domain.BookingRepository
	lockProvider domain.SeatLockProvider
	rdb          *redis.Client
}

func NewBookingService(
	repo domain.BookingRepository,
	lockProvider domain.SeatLockProvider,
	rdb *redis.Client,
) *BookingService {
	return &BookingService{
		repo:         repo,
		lockProvider: lockProvider,
		rdb:          rdb,
	}
}

func (s *BookingService) CreateBooking(ctx context.Context, userID, showID uuid.UUID, seatIDs []uuid.UUID) (*domain.Booking, error) {
	return s.HoldSeats(ctx, userID, showID, seatIDs)
}

func (s *BookingService) HoldSeats(ctx context.Context, userID, showID uuid.UUID, seatIDs []uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if showID == uuid.Nil {
		return nil, errors.New("show_id is required")
	}
	if len(seatIDs) == 0 {
		return nil, domain.ErrEmptySeatSelection
	}

	lockAcquired := false
	if s.lockProvider != nil {
		acquired, err := s.lockProvider.LockAll(ctx, showID, seatIDs, userID, seatHoldTTL)
		if err != nil {
			slog.Warn("redis LockAll failed; falling back to PostgreSQL", "show_id", showID, "error", err)
		} else if !acquired {
			slog.Info("lock contention; rejected before DB", "show_id", showID, "user_id", userID, "seats", len(seatIDs))
			return nil, domain.ErrSeatsUnavailable
		} else {
			slog.Info("lock acquired", "show_id", showID, "user_id", userID, "seats", len(seatIDs), "ttl", seatHoldTTL)
			lockAcquired = true
		}
	}

	booking, err := s.repo.HoldSeats(ctx, userID, showID, seatIDs)
	if err != nil {
		if lockAcquired {
			s.releaseSeatLocks(ctx, showID, seatIDs, userID)
		}
		return nil, err
	}

	s.invalidateSeatMapCache(ctx, showID)
	s.publishSeatUpdate(ctx, showID, booking.SeatIDs, "held", booking.ExpiresAt)
	return booking, nil
}

func (s *BookingService) ConfirmBooking(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if bookingID == uuid.Nil {
		return nil, errors.New("booking_id is required")
	}

	booking, err := s.repo.ConfirmBooking(ctx, userID, bookingID)
	if err != nil {
		return nil, err
	}

	s.releaseSeatLocks(ctx, booking.ShowID, booking.SeatIDs, userID)
	s.invalidateSeatMapCache(ctx, booking.ShowID)
	s.publishSeatUpdate(ctx, booking.ShowID, booking.SeatIDs, "booked", nil)
	return booking, nil
}

func (s *BookingService) CancelBooking(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if bookingID == uuid.Nil {
		return nil, errors.New("booking_id is required")
	}

	booking, err := s.repo.CancelBooking(ctx, userID, bookingID)
	if err != nil {
		return nil, err
	}

	s.releaseSeatLocks(ctx, booking.ShowID, booking.SeatIDs, userID)
	s.invalidateSeatMapCache(ctx, booking.ShowID)
	s.publishSeatUpdate(ctx, booking.ShowID, booking.SeatIDs, "available", nil)
	return booking, nil
}

func (s *BookingService) GetBookingByID(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if bookingID == uuid.Nil {
		return nil, errors.New("booking_id is required")
	}

	return s.repo.GetBookingByID(ctx, userID, bookingID)
}

func (s *BookingService) ListBookings(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	return s.repo.ListBookingsByUser(ctx, userID)
}

func (s *BookingService) releaseSeatLocks(ctx context.Context, showID uuid.UUID, seatIDs []uuid.UUID, userID uuid.UUID) {
	if s.lockProvider == nil || len(seatIDs) == 0 {
		return
	}
	if err := s.lockProvider.UnlockAll(ctx, showID, seatIDs, userID); err != nil {
		slog.Warn("redis UnlockAll failed", "show_id", showID, "error", err)
		return
	}
	slog.Info("lock released", "show_id", showID, "user_id", userID, "seats", len(seatIDs))
}

func (s *BookingService) invalidateSeatMapCache(ctx context.Context, showID uuid.UUID) {
	if s.rdb == nil {
		return
	}
	cacheKey := seatMapCacheKey(showID)
	if err := s.rdb.Del(ctx, cacheKey).Err(); err != nil {
		slog.Warn("redis DEL failed for seatmap", "key", cacheKey, "error", err)
		return
	}
	slog.Info("cache invalidated", "key", cacheKey)
}

func (s *BookingService) publishSeatUpdate(
	ctx context.Context,
	showID uuid.UUID,
	seatIDs []uuid.UUID,
	status string,
	heldUntil *time.Time,
) {
	if s.rdb == nil || showID == uuid.Nil || len(seatIDs) == 0 {
		return
	}

	event := SeatUpdateEvent{
		ShowID:    showID,
		SeatIDs:   seatIDs,
		Status:    status,
		HeldUntil: heldUntil,
		Timestamp: time.Now().UTC(),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		slog.Warn("failed to marshal seat update event", "show_id", showID, "status", status, "error", err)
		return
	}

	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()

	channel := SeatUpdatesChannel(showID)
	if err := s.rdb.Publish(pubCtx, channel, payload).Err(); err != nil {
		slog.Warn("redis PUBLISH failed for seat updates", "channel", channel, "status", status, "error", err)
		return
	}
	slog.Debug("seat update published", "channel", channel, "status", status, "seats", len(seatIDs))
}

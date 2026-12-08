package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	BookingStatusPending   = "PENDING"
	BookingStatusConfirmed = "CONFIRMED"
	BookingStatusFailed    = "FAILED"
	BookingStatusExpired   = "EXPIRED"
	BookingStatusCancelled = "CANCELLED"
)

var (
	ErrSeatsUnavailable   = errors.New("one or more selected seats are unavailable")
	ErrEmptySeatSelection = errors.New("at least one seat_id is required")
	ErrBookingNotFound    = errors.New("booking not found")
	ErrBookingForbidden   = errors.New("you do not have permission to access this booking")
	ErrBookingExpired     = errors.New("booking hold has expired")
	ErrBookingInvalidState = errors.New("booking cannot be modified in its current status")
)

type Booking struct {
	ID          uuid.UUID   `json:"id"`
	UserID      uuid.UUID   `json:"user_id"`
	ShowID      uuid.UUID   `json:"show_id"`
	SeatIDs     []uuid.UUID `json:"seat_ids"`
	Status      string      `json:"status"`
	TotalAmount float64     `json:"total_amount"`
	ExpiresAt   *time.Time  `json:"expires_at,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
}

type CreateBookingRequest struct {
	ShowID  uuid.UUID   `json:"show_id"`
	SeatIDs []uuid.UUID `json:"seat_ids"`
}

func (r *CreateBookingRequest) Validate() error {
	if r.ShowID == uuid.Nil {
		return errors.New("show_id is required")
	}
	if len(r.SeatIDs) == 0 {
		return ErrEmptySeatSelection
	}
	for _, id := range r.SeatIDs {
		if id == uuid.Nil {
			return errors.New("seat_ids cannot contain an empty UUID")
		}
	}
	return nil
}

type BookingRepository interface {
	HoldSeats(ctx context.Context, userID, showID uuid.UUID, seatIDs []uuid.UUID) (*Booking, error)
	ConfirmBooking(ctx context.Context, userID, bookingID uuid.UUID) (*Booking, error)
	CancelBooking(ctx context.Context, userID, bookingID uuid.UUID) (*Booking, error)
	GetBookingByID(ctx context.Context, userID, bookingID uuid.UUID) (*Booking, error)
	ListBookingsByUser(ctx context.Context, userID uuid.UUID) ([]Booking, error)
}

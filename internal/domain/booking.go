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
	ErrBookingExpired       = errors.New("booking hold has expired")
	ErrBookingInvalidState  = errors.New("booking cannot be modified in its current status")
	ErrBookingShowStarted   = errors.New("cannot cancel booking after show has started")
	ErrBookingShowCompleted = errors.New("cannot cancel booking for a completed show")
)

type BookingSeatDetail struct {
	SeatID     uuid.UUID `json:"seat_id"`
	RowLabel   string    `json:"row_label"`
	SeatNumber int       `json:"seat_number"`
	SeatType   string    `json:"seat_type"`
	Price      float64   `json:"price"`
}

type Booking struct {
	ID                   uuid.UUID           `json:"id"`
	UserID               uuid.UUID           `json:"user_id"`
	ShowID               uuid.UUID           `json:"show_id"`
	SeatIDs              []uuid.UUID         `json:"seat_ids"`
	Seats                []BookingSeatDetail `json:"seats,omitempty"`
	MovieID              uuid.UUID           `json:"movie_id,omitempty"`
	MovieTitle           string              `json:"movie_title,omitempty"`
	MoviePosterURL       string              `json:"movie_poster_url,omitempty"`
	MovieLanguage        string              `json:"movie_language,omitempty"`
	MovieDurationMinutes int                 `json:"movie_duration_minutes,omitempty"`
	TheatreName          string              `json:"theatre_name,omitempty"`
	TheatreAddress       string              `json:"theatre_address,omitempty"`
	City                 string              `json:"city,omitempty"`
	ScreenName           string              `json:"screen_name,omitempty"`
	ShowStartTime        *time.Time          `json:"show_start_time,omitempty"`
	ShowEndTime          *time.Time          `json:"show_end_time,omitempty"`
	Status               string              `json:"status"`
	TotalAmount          float64             `json:"total_amount"`
	ExpiresAt            *time.Time          `json:"expires_at,omitempty"`
	CreatedAt            time.Time           `json:"created_at"`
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

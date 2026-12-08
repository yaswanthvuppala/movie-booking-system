package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

type BookingService struct {
	repo domain.BookingRepository
}

func NewBookingService(repo domain.BookingRepository) *BookingService {
	return &BookingService{repo: repo}
}

func (s *BookingService) CreateBooking(ctx context.Context, userID, showID uuid.UUID, seatIDs []uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if showID == uuid.Nil {
		return nil, errors.New("show_id is required")
	}
	if len(seatIDs) == 0 {
		return nil, domain.ErrEmptySeatSelection
	}

	return s.repo.HoldSeats(ctx, userID, showID, seatIDs)
}

func (s *BookingService) ConfirmBooking(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if bookingID == uuid.Nil {
		return nil, errors.New("booking_id is required")
	}

	return s.repo.ConfirmBooking(ctx, userID, bookingID)
}

func (s *BookingService) CancelBooking(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if bookingID == uuid.Nil {
		return nil, errors.New("booking_id is required")
	}

	return s.repo.CancelBooking(ctx, userID, bookingID)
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

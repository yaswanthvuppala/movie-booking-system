package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/service"
)

type stubCancelBookingRepo struct {
	cancelErr error
}

func (r *stubCancelBookingRepo) HoldSeats(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) (*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (r *stubCancelBookingRepo) ConfirmBooking(context.Context, uuid.UUID, uuid.UUID) (*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (r *stubCancelBookingRepo) CancelBooking(context.Context, uuid.UUID, uuid.UUID) (*domain.Booking, error) {
	if r.cancelErr != nil {
		return nil, r.cancelErr
	}
	return &domain.Booking{Status: domain.BookingStatusCancelled}, nil
}

func (r *stubCancelBookingRepo) GetBookingByID(context.Context, uuid.UUID, uuid.UUID) (*domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func (r *stubCancelBookingRepo) ListBookingsByUser(context.Context, uuid.UUID) ([]domain.Booking, error) {
	return nil, errors.New("not implemented")
}

func TestBookingHandler_CancelBookingRejectsStartedOrCompletedShow(t *testing.T) {
	authSvc := service.NewAuthService(nil, "test-jwt-secret")
	userID := uuid.New()
	token := mustSignTestToken(t, authSvc, userID, domain.RoleCustomer)

	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "completed show returns 409", err: domain.ErrBookingShowCompleted},
		{name: "started show returns 409", err: domain.ErrBookingShowStarted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bookingSvc := service.NewBookingService(&stubCancelBookingRepo{cancelErr: tc.err}, nil, nil)
			h := NewBookingHandler(bookingSvc)

			mux := http.NewServeMux()
			mux.Handle("DELETE /api/v1/bookings/{id}", middleware.RequireAuth(authSvc)(http.HandlerFunc(h.CancelBooking)))

			req := httptest.NewRequest(http.MethodDelete, "/api/v1/bookings/"+uuid.NewString(), nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusConflict {
				t.Fatalf("expected 409 Conflict, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

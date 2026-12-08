package handler

import (
	"errors"
	"net/http"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/service"
)

type BookingHandler struct {
	bookingService *service.BookingService
}

func NewBookingHandler(bookingService *service.BookingService) *BookingHandler {
	return &BookingHandler{bookingService: bookingService}
}

func (h *BookingHandler) CreateBooking(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req domain.CreateBookingRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	booking, err := h.bookingService.CreateBooking(r.Context(), userID, req.ShowID, req.SeatIDs)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrSeatsUnavailable):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrEmptySeatSelection):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrReferenceNotFound):
			writeError(w, http.StatusNotFound, "referenced user or show not found")
		default:
			writeError(w, http.StatusInternalServerError, "failed to create booking")
		}
		return
	}

	writeJSON(w, http.StatusCreated, booking)
}

package handler

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/service"
)

const maxWebhookBodySize = 1 << 20 // 1 MB

type PaymentHandler struct {
	paymentService *service.PaymentService
}

func NewPaymentHandler(paymentService *service.PaymentService) *PaymentHandler {
	return &PaymentHandler{paymentService: paymentService}
}

func (h *PaymentHandler) InitiatePayment(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	bookingID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		writeError(w, http.StatusBadRequest, domain.ErrIdempotencyKeyRequired.Error())
		return
	}

	payment, created, err := h.paymentService.InitiatePayment(r.Context(), userID, bookingID, idempotencyKey)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrIdempotencyKeyRequired):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrIdempotencyKeyConflict), errors.Is(err, domain.ErrBookingInvalidState):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrBookingNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrBookingForbidden):
			writeError(w, http.StatusForbidden, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to initiate payment")
		}
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"payment": payment,
		"created": created,
	})
}

func (h *PaymentHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodySize)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read webhook payload")
		return
	}

	signature := r.Header.Get("X-Webhook-Signature")
	if !h.paymentService.VerifyWebhookSignature(rawBody, signature) {
		writeError(w, http.StatusUnauthorized, domain.ErrInvalidWebhookSignature.Error())
		return
	}

	var payload domain.PaymentWebhookPayload
	if err := decodeStrictJSONReader(bytes.NewReader(rawBody), &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.paymentService.ProcessWebhook(r.Context(), rawBody, signature, payload)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidWebhookSignature):
			writeError(w, http.StatusUnauthorized, err.Error())
		case errors.Is(err, domain.ErrPaymentNotFound), errors.Is(err, domain.ErrBookingNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		default:
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	writeJSON(w, http.StatusOK, result)
}

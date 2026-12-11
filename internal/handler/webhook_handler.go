package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"movie-booking-system/internal/domain"
)

const maxWebhookBodySize = 1 << 20 // 1 MB

// HandleWebhook handles both Razorpay webhook deliveries (X-Razorpay-Signature)
// and internal/test HMAC webhook deliveries (X-Webhook-Signature).
func (h *PaymentHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, ok := readWebhookBody(w, r)
	if !ok {
		return
	}

	if rzpSig := r.Header.Get("X-Razorpay-Signature"); rzpSig != "" {
		h.processRazorpayWebhookBody(w, r, rawBody, rzpSig)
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
		writeWebhookServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// HandleRazorpayWebhook verifies X-Razorpay-Signature on raw bytes before parsing
// Razorpay's webhook JSON envelope and dispatching the event to PaymentService.
func (h *PaymentHandler) HandleRazorpayWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, ok := readWebhookBody(w, r)
	if !ok {
		return
	}

	signature := r.Header.Get("X-Razorpay-Signature")
	h.processRazorpayWebhookBody(w, r, rawBody, signature)
}

func (h *PaymentHandler) processRazorpayWebhookBody(
	w http.ResponseWriter,
	r *http.Request,
	rawBody []byte,
	signature string,
) {
	if !h.paymentService.VerifyWebhookSignature(rawBody, signature) {
		writeError(w, http.StatusUnauthorized, domain.ErrInvalidWebhookSignature.Error())
		return
	}

	var envelope domain.RazorpayWebhookEnvelope
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		writeError(w, http.StatusBadRequest, "invalid razorpay webhook json payload")
		return
	}

	result, err := h.paymentService.ProcessRazorpayWebhook(r.Context(), rawBody, signature, envelope)
	if err != nil {
		writeWebhookServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func readWebhookBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodySize)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read webhook payload")
		return nil, false
	}
	return rawBody, true
}

func writeWebhookServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidWebhookSignature):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, domain.ErrPaymentNotFound), errors.Is(err, domain.ErrBookingNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/payment"
	"movie-booking-system/internal/service"
)

type spyWebhookRepo struct {
	payments           map[uuid.UUID]*domain.Payment
	lastWebhookPayload domain.PaymentWebhookPayload
	webhookRes         *domain.WebhookResult
	webhookErr         error
	updatedGatewayRefs []string
}

func newSpyWebhookRepo() *spyWebhookRepo {
	return &spyWebhookRepo{payments: make(map[uuid.UUID]*domain.Payment)}
}

func (r *spyWebhookRepo) CreateOrGetIdempotentPayment(_ context.Context, _ uuid.UUID, bookingID uuid.UUID, key string) (*domain.Payment, bool, error) {
	p := &domain.Payment{
		ID:             uuid.New(),
		BookingID:      bookingID,
		IdempotencyKey: key,
		Amount:         350,
		Status:         domain.PaymentStatusInitiated,
		CreatedAt:      time.Now().UTC(),
	}
	r.payments[p.ID] = p
	copyP := *p
	return &copyP, true, nil
}

func (r *spyWebhookRepo) UpdateGatewayRef(_ context.Context, paymentID uuid.UUID, ref string) (*domain.Payment, error) {
	r.updatedGatewayRefs = append(r.updatedGatewayRefs, ref)
	if p, ok := r.payments[paymentID]; ok {
		p.GatewayRef = ref
		copyP := *p
		return &copyP, nil
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *spyWebhookRepo) MarkPaymentFailed(_ context.Context, paymentID uuid.UUID) (*domain.Payment, error) {
	if p, ok := r.payments[paymentID]; ok {
		p.Status = domain.PaymentStatusFailed
		copyP := *p
		return &copyP, nil
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *spyWebhookRepo) ProcessPaymentWebhook(_ context.Context, payload domain.PaymentWebhookPayload) (*domain.WebhookResult, error) {
	r.lastWebhookPayload = payload
	if r.webhookErr != nil {
		return nil, r.webhookErr
	}
	return r.webhookRes, nil
}

func TestWebhookHandler_RazorpayEvents(t *testing.T) {
	const rzpSecret = "rzp_whsec_handler_test"

	newTestMux := func(repo domain.PaymentRepository, gw domain.PaymentGateway) (*http.ServeMux, *service.PaymentService) {
		svc := service.NewPaymentService(repo, gw, nil, nil, rzpSecret)
		h := NewPaymentHandler(svc)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /api/v1/webhooks/payment", h.HandleWebhook)
		mux.HandleFunc("POST /api/v1/webhooks/razorpay", h.HandleRazorpayWebhook)
		return mux, svc
	}

	t.Run("rejects invalid or missing X-Razorpay-Signature with 401 before unmarshaling", func(t *testing.T) {
		repo := newSpyWebhookRepo()
		gw := payment.NewMockPaymentGateway()
		mux, _ := newTestMux(repo, gw)

		// Malformed JSON should still yield 401 when signature is invalid, proving signature runs before JSON unmarshaling.
		rawBody := []byte(`{not-valid-json`)

		for _, route := range []string{"/api/v1/webhooks/razorpay", "/api/v1/webhooks/payment"} {
			req := httptest.NewRequest(http.MethodPost, route, bytes.NewReader(rawBody))
			req.Header.Set("X-Razorpay-Signature", "bad-signature")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s: expected 401 Unauthorized, got %d: %s", route, rec.Code, rec.Body.String())
			}
		}

		reqMissing := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/razorpay", bytes.NewReader(rawBody))
		recMissing := httptest.NewRecorder()
		mux.ServeHTTP(recMissing, reqMissing)
		if recMissing.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 when X-Razorpay-Signature is missing, got %d", recMissing.Code)
		}
	})

	t.Run("payment.captured looks up by orderID and confirms booking", func(t *testing.T) {
		repo := newSpyWebhookRepo()
		gw := payment.NewMockPaymentGateway()
		p := &domain.Payment{
			ID:         uuid.New(),
			BookingID:  uuid.New(),
			Amount:     350,
			Status:     domain.PaymentStatusSucceeded,
			GatewayRef: "order_Cap123",
		}
		repo.payments[p.ID] = p
		repo.webhookRes = &domain.WebhookResult{
			Payment:           p,
			BookingStatus:     domain.BookingStatusConfirmed,
			OutboxEventPlaced: true,
		}
		mux, _ := newTestMux(repo, gw)

		rawBody := []byte(`{
			"entity":"event",
			"event":"payment.captured",
			"payload":{
				"payment":{
					"entity":{
						"id":"pay_Cap999",
						"order_id":"order_Cap123",
						"status":"captured",
						"amount":35000,
						"extra_unknown_field":true
					}
				}
			}
		}`)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payment", bytes.NewReader(rawBody))
		req.Header.Set("X-Razorpay-Signature", signBody(rzpSecret, rawBody))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
		if repo.lastWebhookPayload.GatewayRef != "order_Cap123" || repo.lastWebhookPayload.Status != domain.PaymentStatusSucceeded {
			t.Fatalf("unexpected repo webhook payload: %+v", repo.lastWebhookPayload)
		}

		var got domain.WebhookResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if got.BookingStatus != domain.BookingStatusConfirmed || !got.OutboxEventPlaced {
			t.Fatalf("unexpected webhook result: %+v", got)
		}
	})

	t.Run("order.paid when seat lock expired stores razorpayPaymentID and triggers refund", func(t *testing.T) {
		repo := newSpyWebhookRepo()
		gw := payment.NewMockPaymentGateway()
		p := &domain.Payment{
			ID:         uuid.New(),
			BookingID:  uuid.New(),
			Amount:     500,
			Status:     domain.PaymentStatusRefunded,
			GatewayRef: "order_Exp123",
		}
		repo.payments[p.ID] = p
		repo.webhookRes = &domain.WebhookResult{
			Payment:        p,
			BookingStatus:  domain.BookingStatusFailed,
			RefundRequired: true,
		}
		mux, svc := newTestMux(repo, gw)

		rawBody := []byte(`{
			"event":"order.paid",
			"payload":{
				"payment":{"entity":{"id":"pay_Late555","order_id":"order_Exp123","status":"captured"}}
			}
		}`)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/razorpay", bytes.NewReader(rawBody))
		req.Header.Set("X-Razorpay-Signature", signBody(rzpSecret, rawBody))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		svc.WaitPendingRefunds()

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(repo.updatedGatewayRefs) != 1 || repo.updatedGatewayRefs[0] != "pay_Late555" {
			t.Fatalf("expected UpdateGatewayRef to store pay_Late555, got %v", repo.updatedGatewayRefs)
		}
		refundCalls := gw.RefundCalls()
		if len(refundCalls) != 1 {
			t.Fatalf("expected 1 refund call, got %d", len(refundCalls))
		}
		if refundCalls[0].GatewayRef != "pay_Late555" || refundCalls[0].Amount != 500 {
			t.Fatalf("unexpected refund request: %+v", refundCalls[0])
		}
	})

	t.Run("payment.failed forwards FAILED status for orderID", func(t *testing.T) {
		repo := newSpyWebhookRepo()
		gw := payment.NewMockPaymentGateway()
		p := &domain.Payment{
			ID:         uuid.New(),
			BookingID:  uuid.New(),
			Amount:     350,
			Status:     domain.PaymentStatusFailed,
			GatewayRef: "order_Fail123",
		}
		repo.payments[p.ID] = p
		repo.webhookRes = &domain.WebhookResult{
			Payment:       p,
			BookingStatus: domain.BookingStatusFailed,
		}
		mux, _ := newTestMux(repo, gw)

		rawBody := []byte(`{
			"event":"payment.failed",
			"payload":{
				"payment":{"entity":{"id":"pay_Fail999","order_id":"order_Fail123","status":"failed"}}
			}
		}`)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/razorpay", bytes.NewReader(rawBody))
		req.Header.Set("X-Razorpay-Signature", signBody(rzpSecret, rawBody))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
		if repo.lastWebhookPayload.GatewayRef != "order_Fail123" || repo.lastWebhookPayload.Status != domain.PaymentStatusFailed {
			t.Fatalf("unexpected repo webhook payload: %+v", repo.lastWebhookPayload)
		}
		if len(gw.RefundCalls()) != 0 {
			t.Fatalf("did not expect refund on payment.failed")
		}
	})

	t.Run("unhandled event returns 200 OK without touching repo", func(t *testing.T) {
		repo := newSpyWebhookRepo()
		gw := payment.NewMockPaymentGateway()
		mux, _ := newTestMux(repo, gw)

		rawBody := []byte(`{"event":"payment.authorized","payload":{"payment":{"entity":{"id":"pay_Auth1","order_id":"order_Auth1","status":"authorized"}}}}`)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/razorpay", bytes.NewReader(rawBody))
		req.Header.Set("X-Razorpay-Signature", signBody(rzpSecret, rawBody))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for unhandled event, got %d: %s", rec.Code, rec.Body.String())
		}
		if repo.lastWebhookPayload.GatewayRef != "" {
			t.Fatalf("expected repo not to be called for unhandled event, got %+v", repo.lastWebhookPayload)
		}

		var got domain.WebhookResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if !got.Ignored || got.Event != "payment.authorized" {
			t.Fatalf("expected Ignored=true and Event=payment.authorized, got %+v", got)
		}
	})

	t.Run("already-processed event returns 200 OK without re-refunding", func(t *testing.T) {
		repo := newSpyWebhookRepo()
		gw := payment.NewMockPaymentGateway()
		p := &domain.Payment{
			ID:         uuid.New(),
			BookingID:  uuid.New(),
			Amount:     400,
			Status:     domain.PaymentStatusSucceeded,
			GatewayRef: "order_Dup123",
		}
		repo.payments[p.ID] = p
		repo.webhookRes = &domain.WebhookResult{
			Payment:          p,
			BookingStatus:    domain.BookingStatusConfirmed,
			AlreadyProcessed: true,
			RefundRequired:   true, // should still be ignored because AlreadyProcessed is true
		}
		mux, _ := newTestMux(repo, gw)

		rawBody := []byte(`{"event":"order.paid","payload":{"payment":{"entity":{"id":"pay_Dup1","order_id":"order_Dup123","status":"captured"}}}}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/razorpay", bytes.NewReader(rawBody))
		req.Header.Set("X-Razorpay-Signature", signBody(rzpSecret, rawBody))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for duplicate event, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(gw.RefundCalls()) != 0 {
			t.Fatalf("expected 0 refund calls for already-processed webhook, got %d", len(gw.RefundCalls()))
		}
	})
}

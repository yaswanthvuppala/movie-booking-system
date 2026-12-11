package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/payment"
)

type stubPaymentRepo struct {
	paymentsByKey map[string]*domain.Payment
	webhookRes    *domain.WebhookResult
	webhookErr    error
	markedFailed  bool
}

func (r *stubPaymentRepo) CreateOrGetIdempotentPayment(_ context.Context, _ uuid.UUID, bookingID uuid.UUID, key string) (*domain.Payment, bool, error) {
	if p, ok := r.paymentsByKey[key]; ok {
		copyP := *p
		return &copyP, false, nil
	}
	p := &domain.Payment{
		ID:             uuid.New(),
		BookingID:      bookingID,
		IdempotencyKey: key,
		Amount:         350,
		Status:         domain.PaymentStatusInitiated,
		CreatedAt:      time.Now().UTC(),
	}
	r.paymentsByKey[key] = p
	copyP := *p
	return &copyP, true, nil
}

func (r *stubPaymentRepo) UpdateGatewayRef(_ context.Context, paymentID uuid.UUID, ref string) (*domain.Payment, error) {
	for _, p := range r.paymentsByKey {
		if p.ID == paymentID {
			p.GatewayRef = ref
			copyP := *p
			return &copyP, nil
		}
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *stubPaymentRepo) MarkPaymentFailed(_ context.Context, paymentID uuid.UUID) (*domain.Payment, error) {
	for _, p := range r.paymentsByKey {
		if p.ID == paymentID {
			p.Status = domain.PaymentStatusFailed
			r.markedFailed = true
			copyP := *p
			return &copyP, nil
		}
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *stubPaymentRepo) ProcessPaymentWebhook(_ context.Context, _ domain.PaymentWebhookPayload) (*domain.WebhookResult, error) {
	return r.webhookRes, r.webhookErr
}

func TestPaymentService_GatewayFailureAndWebhookRefund(t *testing.T) {
	ctx := context.Background()
	const secret = "unit-webhook-secret"

	t.Run("marks payment FAILED when gateway InitiateCharge errors", func(t *testing.T) {
		repo := &stubPaymentRepo{paymentsByKey: make(map[string]*domain.Payment)}
		gw := payment.NewMockPaymentGateway()
		gw.ChargeErr = errors.New("gateway timeout")
		svc := NewPaymentService(repo, gw, nil, nil, secret)

		_, _, err := svc.InitiatePayment(ctx, uuid.New(), uuid.New(), "idem-fail-1")
		if err == nil {
			t.Fatalf("expected error when gateway fails")
		}
		if !repo.markedFailed {
			t.Fatalf("expected payment to be marked FAILED after gateway error")
		}
	})

	t.Run("triggers refund and unlocks Redis seats when RefundRequired is true", func(t *testing.T) {
		showID := uuid.New()
		userID := uuid.New()
		seatID := uuid.New()
		p := &domain.Payment{
			ID:         uuid.New(),
			BookingID:  uuid.New(),
			Amount:     400,
			Status:     domain.PaymentStatusRefunded,
			GatewayRef: "mock_chg_abc",
		}
		repo := &stubPaymentRepo{
			paymentsByKey: make(map[string]*domain.Payment),
			webhookRes: &domain.WebhookResult{
				Payment:        p,
				BookingStatus:  domain.BookingStatusFailed,
				ShowID:         showID,
				UserID:         userID,
				SeatIDs:        []uuid.UUID{seatID},
				RefundRequired: true,
			},
		}
		gw := payment.NewMockPaymentGateway()
		locker := &stubSeatLockProvider{}
		svc := NewPaymentService(repo, gw, locker, nil, secret)

		rawBody := []byte(`{"status":"SUCCEEDED"}`)
		sig := signWebhookPayload(secret, rawBody)

		res, err := svc.ProcessWebhook(ctx, rawBody, sig, domain.PaymentWebhookPayload{
			PaymentID: p.ID,
			Status:    domain.PaymentStatusSucceeded,
		})
		if err != nil {
			t.Fatalf("ProcessWebhook failed: %v", err)
		}
		if !res.RefundRequired || len(gw.RefundCalls()) != 1 {
			t.Fatalf("expected 1 refund call, got %d", len(gw.RefundCalls()))
		}
		if locker.unlockCalls != 1 {
			t.Fatalf("expected 1 Redis UnlockAll call, got %d", locker.unlockCalls)
		}
	})
}

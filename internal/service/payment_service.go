package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

type PaymentService struct {
	repo          domain.PaymentRepository
	gateway       domain.PaymentGateway
	lockProvider  domain.SeatLockProvider
	rdb           *redis.Client
	publisher     SeatEventPublisher
	webhookSecret []byte
	refundWg      sync.WaitGroup
}

func NewPaymentService(
	repo domain.PaymentRepository,
	gateway domain.PaymentGateway,
	lockProvider domain.SeatLockProvider,
	rdb *redis.Client,
	webhookSecret string,
) *PaymentService {
	return &PaymentService{
		repo:          repo,
		gateway:       gateway,
		lockProvider:  lockProvider,
		rdb:           rdb,
		publisher:     NewRedisSeatEventPublisher(rdb),
		webhookSecret: []byte(webhookSecret),
	}
}

// SetSeatEventPublisher overrides the default RedisSeatEventPublisher so callers
// can share a single publisher instance across services or inject a test stub.
func (s *PaymentService) SetSeatEventPublisher(pub SeatEventPublisher) {
	if pub != nil {
		s.publisher = pub
	}
}

func (s *PaymentService) InitiatePayment(
	ctx context.Context,
	userID, bookingID uuid.UUID,
	idempotencyKey string,
) (*domain.Payment, bool, error) {
	if userID == uuid.Nil {
		return nil, false, errors.New("user_id is required")
	}
	if bookingID == uuid.Nil {
		return nil, false, errors.New("booking_id is required")
	}

	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return nil, false, domain.ErrIdempotencyKeyRequired
	}

	payment, created, err := s.repo.CreateOrGetIdempotentPayment(ctx, userID, bookingID, idempotencyKey)
	if err != nil {
		return nil, false, err
	}
	if !created {
		return payment, false, nil
	}

	chargeResp, err := s.gateway.InitiateCharge(ctx, domain.ChargeRequest{
		PaymentID:      payment.ID,
		BookingID:      payment.BookingID,
		Amount:         payment.Amount,
		Currency:       "INR",
		IdempotencyKey: payment.IdempotencyKey,
	})
	if err != nil {
		if _, markErr := s.repo.MarkPaymentFailed(ctx, payment.ID); markErr != nil {
			log.Printf("warning: failed to mark payment %s FAILED after gateway error: %v", payment.ID, markErr)
		}
		return nil, false, fmt.Errorf("initiate gateway charge: %w", err)
	}

	updated, err := s.repo.UpdateGatewayRef(ctx, payment.ID, chargeResp.GatewayRef)
	if err != nil {
		return nil, false, err
	}

	return updated, true, nil
}

type webhookSignatureVerifier interface {
	VerifyWebhookSignature(rawBody []byte, signature string) bool
}

type checkoutSignatureVerifier interface {
	VerifyCheckoutSignature(orderID, paymentID, signature string) bool
}

// VerifyCheckoutCallback validates Razorpay Standard Checkout's browser callback signature
// without mutating booking or seat state (webhooks remain the authoritative source of truth).
func (s *PaymentService) VerifyCheckoutCallback(
	ctx context.Context,
	req domain.CheckoutVerifyRequest,
) (*domain.CheckoutVerifyResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	orderID := strings.TrimSpace(req.RazorpayOrderID)
	paymentID := strings.TrimSpace(req.RazorpayPaymentID)
	sig := strings.TrimSpace(req.RazorpaySignature)
	if orderID == "" || paymentID == "" || sig == "" {
		return nil, errors.New("razorpay_order_id, razorpay_payment_id, and razorpay_signature are required")
	}

	verifier, ok := s.gateway.(checkoutSignatureVerifier)
	if !ok {
		return nil, errors.New("active payment gateway does not support checkout signature verification")
	}
	if !verifier.VerifyCheckoutSignature(orderID, paymentID, sig) {
		return nil, domain.ErrInvalidCheckoutSignature
	}

	return &domain.CheckoutVerifyResponse{
		Verified:  true,
		OrderID:   orderID,
		PaymentID: paymentID,
		Status:    "SIGNATURE_VERIFIED_AWAITING_WEBHOOK",
	}, nil
}

// VerifyWebhookSignature validates webhook HMAC-SHA256 signatures in constant time.
func (s *PaymentService) VerifyWebhookSignature(rawBody []byte, signatureHeader string) bool {
	if len(s.webhookSecret) == 0 {
		if verifier, ok := s.gateway.(webhookSignatureVerifier); ok {
			return verifier.VerifyWebhookSignature(rawBody, signatureHeader)
		}
		return false
	}

	sigHex := strings.TrimSpace(signatureHeader)
	sigHex = strings.TrimPrefix(sigHex, "sha256=")
	if sigHex == "" {
		return false
	}

	providedMAC, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, s.webhookSecret)
	mac.Write(rawBody)
	expectedMAC := mac.Sum(nil)

	return hmac.Equal(providedMAC, expectedMAC)
}

func (s *PaymentService) ProcessWebhook(
	ctx context.Context,
	rawBody []byte,
	signatureHeader string,
	payload domain.PaymentWebhookPayload,
) (*domain.WebhookResult, error) {
	if !s.VerifyWebhookSignature(rawBody, signatureHeader) {
		return nil, domain.ErrInvalidWebhookSignature
	}

	payload.Status = strings.TrimSpace(strings.ToUpper(payload.Status))
	if payload.Status != domain.PaymentStatusSucceeded && payload.Status != domain.PaymentStatusFailed {
		return nil, errors.New("webhook status must be SUCCEEDED or FAILED")
	}

	res, err := s.repo.ProcessPaymentWebhook(ctx, payload)
	if err != nil {
		return nil, err
	}
	if res.AlreadyProcessed {
		return res, nil
	}

	s.finalizeWebhookPostCommit(ctx, res, "")
	return res, nil
}

// ProcessRazorpayWebhook processes Razorpay payment.captured, order.paid, and payment.failed events idempotently.
func (s *PaymentService) ProcessRazorpayWebhook(
	ctx context.Context,
	rawBody []byte,
	signatureHeader string,
	envelope domain.RazorpayWebhookEnvelope,
) (*domain.WebhookResult, error) {
	if !s.VerifyWebhookSignature(rawBody, signatureHeader) {
		return nil, domain.ErrInvalidWebhookSignature
	}

	event := strings.TrimSpace(envelope.Event)
	var targetStatus string
	switch event {
	case "payment.captured", "order.paid":
		targetStatus = domain.PaymentStatusSucceeded
	case "payment.failed":
		targetStatus = domain.PaymentStatusFailed
	default:
		return &domain.WebhookResult{
			Ignored: true,
			Event:   event,
		}, nil
	}

	razorpayPaymentID, orderID, _ := extractRazorpayWebhookFields(envelope)
	if orderID == "" {
		return nil, errors.New("razorpay webhook missing payload.payment.entity.order_id")
	}

	res, err := s.repo.ProcessPaymentWebhook(ctx, domain.PaymentWebhookPayload{
		GatewayRef:          orderID,
		AlternateGatewayRef: razorpayPaymentID,
		Status:              targetStatus,
	})
	if err != nil {
		return nil, err
	}
	res.Event = event
	if res.AlreadyProcessed {
		return res, nil
	}

	s.finalizeWebhookPostCommit(ctx, res, razorpayPaymentID)
	return res, nil
}

func extractRazorpayWebhookFields(envelope domain.RazorpayWebhookEnvelope) (razorpayPaymentID, orderID, status string) {
	if envelope.Payload.Payment != nil {
		razorpayPaymentID = strings.TrimSpace(envelope.Payload.Payment.Entity.ID)
		orderID = strings.TrimSpace(envelope.Payload.Payment.Entity.OrderID)
		status = strings.TrimSpace(envelope.Payload.Payment.Entity.Status)
	}
	if orderID == "" && envelope.Payload.Order != nil {
		orderID = strings.TrimSpace(envelope.Payload.Order.Entity.ID)
	}
	return razorpayPaymentID, orderID, status
}

// WaitPendingRefunds waits for any in-process fallback refund goroutines to finish.
func (s *PaymentService) WaitPendingRefunds() {
	s.refundWg.Wait()
}

func (s *PaymentService) finalizeWebhookPostCommit(
	ctx context.Context,
	res *domain.WebhookResult,
	razorpayPaymentID string,
) {
	if res.RefundRequired && res.Payment != nil && !res.OutboxEventPlaced {
		refundTargetID := strings.TrimSpace(razorpayPaymentID)
		if refundTargetID != "" && refundTargetID != res.Payment.GatewayRef {
			updated, err := s.repo.UpdateGatewayRef(ctx, res.Payment.ID, refundTargetID)
			if err != nil {
				log.Printf("warning: failed to store razorpay payment id %s for payment %s: %v", refundTargetID, res.Payment.ID, err)
				res.Payment.GatewayRef = refundTargetID
			} else {
				res.Payment = updated
			}
		} else if refundTargetID == "" {
			refundTargetID = res.Payment.GatewayRef
		}

		s.dispatchAsyncRefund(domain.RefundRequest{
			PaymentID:  res.Payment.ID,
			BookingID:  res.Payment.BookingID,
			GatewayRef: refundTargetID,
			Amount:     res.Payment.Amount,
			Reason:     "seat_lock_expired_mid_payment",
		})
	}

	// Release Redis seat locks and invalidate seatmap cache after commit.
	if s.lockProvider != nil && res.ShowID != uuid.Nil && len(res.SeatIDs) > 0 && res.UserID != uuid.Nil {
		if err := s.lockProvider.UnlockAll(ctx, res.ShowID, res.SeatIDs, res.UserID); err != nil {
			log.Printf("warning: redis UnlockAll failed on webhook for show %s: %v", res.ShowID, err)
		}
	}
	if s.rdb != nil && res.ShowID != uuid.Nil {
		cacheKey := seatMapCacheKey(res.ShowID)
		if err := s.rdb.Del(ctx, cacheKey).Err(); err != nil {
			log.Printf("warning: redis DEL failed for key %s on webhook: %v", cacheKey, err)
		}
	}

	switch {
	case res.BookingStatus == domain.BookingStatusConfirmed && res.ShowID != uuid.Nil && len(res.SeatIDs) > 0:
		s.publishSeatUpdate(ctx, res.ShowID, res.SeatIDs, "booked", nil)
	case res.BookingStatus == domain.BookingStatusFailed && res.ShowID != uuid.Nil && len(res.ReleasedSeatIDs) > 0:
		s.publishSeatUpdate(ctx, res.ShowID, res.ReleasedSeatIDs, "available", nil)
	}
}

func (s *PaymentService) publishSeatUpdate(
	ctx context.Context,
	showID uuid.UUID,
	seatIDs []uuid.UUID,
	status string,
	heldUntil *time.Time,
) {
	if s.publisher == nil {
		return
	}
	s.publisher.PublishSeatUpdate(ctx, showID, seatIDs, status, heldUntil)
}

func (s *PaymentService) dispatchAsyncRefund(req domain.RefundRequest) {
	if s.gateway == nil {
		return
	}

	s.refundWg.Add(1)
	go func() {
		defer s.refundWg.Done()

		backoffs := []time.Duration{200 * time.Millisecond, 500 * time.Millisecond, 1 * time.Second}
		for attempt := 1; attempt <= len(backoffs); attempt++ {
			attemptCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			_, err := s.gateway.Refund(attemptCtx, req)
			cancel()
			if err == nil {
				return
			}
			log.Printf("warning: async gateway refund attempt %d/%d failed for payment %s (booking %s): %v",
				attempt, len(backoffs), req.PaymentID, req.BookingID, err)
			if attempt < len(backoffs) {
				time.Sleep(backoffs[attempt-1])
			}
		}
	}()
}

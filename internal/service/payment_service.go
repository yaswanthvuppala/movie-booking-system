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

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

type PaymentService struct {
	repo          domain.PaymentRepository
	gateway       domain.PaymentGateway
	lockProvider  domain.SeatLockProvider
	rdb           *redis.Client
	webhookSecret []byte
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
		webhookSecret: []byte(webhookSecret),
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

// VerifyWebhookSignature validates X-Webhook-Signature using constant-time HMAC-SHA256 comparison.
func (s *PaymentService) VerifyWebhookSignature(rawBody []byte, signatureHeader string) bool {
	if len(s.webhookSecret) == 0 {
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

	if res.RefundRequired {
		if _, err := s.gateway.Refund(ctx, domain.RefundRequest{
			PaymentID:  res.Payment.ID,
			BookingID:  res.Payment.BookingID,
			GatewayRef: res.Payment.GatewayRef,
			Amount:     res.Payment.Amount,
			Reason:     "seat_lock_expired_mid_payment",
		}); err != nil {
			log.Printf("warning: gateway refund failed for payment %s (booking %s): %v", res.Payment.ID, res.Payment.BookingID, err)
		}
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

	return res, nil
}

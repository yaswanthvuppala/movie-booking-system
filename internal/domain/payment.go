package domain

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	PaymentStatusInitiated = "INITIATED"
	PaymentStatusSucceeded = "SUCCEEDED"
	PaymentStatusFailed    = "FAILED"
	PaymentStatusRefunded  = "REFUNDED"

	OutboxStatusPending    = "PENDING"
	OutboxStatusPublished  = "PUBLISHED"
	OutboxStatusDeadLetter = "DEAD_LETTER"

	OutboxEventBookingConfirmed = "BookingConfirmed"
	OutboxEventRefundRequested  = "RefundRequested"
)

var (
	ErrPaymentNotFound         = errors.New("payment not found")
	ErrIdempotencyKeyRequired  = errors.New("Idempotency-Key header is required")
	ErrIdempotencyKeyConflict   = errors.New("idempotency key already used for a different booking")
	ErrInvalidWebhookSignature  = errors.New("invalid webhook signature")
	ErrInvalidCheckoutSignature = errors.New("invalid razorpay checkout signature")
)

type Payment struct {
	ID             uuid.UUID `json:"id"`
	BookingID      uuid.UUID `json:"booking_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Amount         float64   `json:"amount"`
	Status         string    `json:"status"`
	GatewayRef     string    `json:"gateway_ref,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type OutboxEvent struct {
	ID          uuid.UUID       `json:"id"`
	EventType   string          `json:"event_type"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	Attempts    int             `json:"attempts"`
	CreatedAt   time.Time       `json:"created_at"`
	PublishedAt *time.Time      `json:"published_at,omitempty"`
}

type ChargeRequest struct {
	PaymentID      uuid.UUID `json:"payment_id"`
	BookingID      uuid.UUID `json:"booking_id"`
	Amount         float64   `json:"amount"`
	Currency       string    `json:"currency"`
	IdempotencyKey string    `json:"idempotency_key"`
}

type ChargeResponse struct {
	GatewayRef string `json:"gateway_ref"`
	Status     string `json:"status"`
}

type RefundRequest struct {
	PaymentID  uuid.UUID `json:"payment_id"`
	BookingID  uuid.UUID `json:"booking_id"`
	GatewayRef string    `json:"gateway_ref"`
	Amount     float64   `json:"amount"`
	Reason     string    `json:"reason"`
}

type RefundResponse struct {
	RefundRef string `json:"refund_ref"`
	Status    string `json:"status"`
}

type PaymentWebhookPayload struct {
	EventID             string    `json:"event_id,omitempty"`
	PaymentID           uuid.UUID `json:"payment_id,omitempty"`
	BookingID           uuid.UUID `json:"booking_id,omitempty"`
	IdempotencyKey      string    `json:"idempotency_key,omitempty"`
	GatewayRef          string    `json:"gateway_ref,omitempty"`
	AlternateGatewayRef string    `json:"-"`
	Status              string    `json:"status"`
}

type RazorpayWebhookEnvelope struct {
	Event   string                 `json:"event"`
	Payload RazorpayWebhookPayload `json:"payload"`
}

type RazorpayWebhookPayload struct {
	Payment *RazorpayPaymentContainer `json:"payment,omitempty"`
	Order   *RazorpayOrderContainer   `json:"order,omitempty"`
}

type RazorpayPaymentContainer struct {
	Entity RazorpayPaymentEntity `json:"entity"`
}

type RazorpayOrderContainer struct {
	Entity RazorpayOrderEntity `json:"entity"`
}

type RazorpayPaymentEntity struct {
	ID      string `json:"id"`
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
}

type RazorpayOrderEntity struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type WebhookResult struct {
	Payment           *Payment    `json:"payment,omitempty"`
	BookingStatus     string      `json:"booking_status,omitempty"`
	ShowID            uuid.UUID   `json:"show_id,omitempty"`
	UserID            uuid.UUID   `json:"user_id,omitempty"`
	SeatIDs           []uuid.UUID `json:"seat_ids,omitempty"`
	ReleasedSeatIDs   []uuid.UUID `json:"released_seat_ids,omitempty"`
	AlreadyProcessed  bool        `json:"already_processed"`
	RefundRequired    bool        `json:"refund_required"`
	OutboxEventPlaced bool        `json:"outbox_event_placed"`
	Ignored           bool        `json:"ignored,omitempty"`
	Event             string      `json:"event,omitempty"`
}

type CheckoutVerifyRequest struct {
	RazorpayOrderID   string `json:"razorpay_order_id"`
	RazorpayPaymentID string `json:"razorpay_payment_id"`
	RazorpaySignature string `json:"razorpay_signature"`
}

type CheckoutVerifyResponse struct {
	Verified  bool   `json:"verified"`
	OrderID   string `json:"order_id"`
	PaymentID string `json:"payment_id"`
	Status    string `json:"status"`
}

type PaymentGateway interface {
	InitiateCharge(ctx context.Context, req ChargeRequest) (*ChargeResponse, error)
	Refund(ctx context.Context, req RefundRequest) (*RefundResponse, error)
}

type PaymentRepository interface {
	CreateOrGetIdempotentPayment(ctx context.Context, userID, bookingID uuid.UUID, idempotencyKey string) (*Payment, bool, error)
	UpdateGatewayRef(ctx context.Context, paymentID uuid.UUID, gatewayRef string) (*Payment, error)
	MarkPaymentFailed(ctx context.Context, paymentID uuid.UUID) (*Payment, error)
	ProcessPaymentWebhook(ctx context.Context, payload PaymentWebhookPayload) (*WebhookResult, error)
}

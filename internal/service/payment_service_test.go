package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/payment"
)

type recordedSeatEvent struct {
	showID    uuid.UUID
	seatIDs   []uuid.UUID
	status    string
	heldUntil *time.Time
}

type stubSeatEventPublisher struct {
	mu     sync.Mutex
	events []recordedSeatEvent
}

func (p *stubSeatEventPublisher) PublishSeatUpdate(_ context.Context, showID uuid.UUID, seatIDs []uuid.UUID, status string, heldUntil *time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	copied := make([]uuid.UUID, len(seatIDs))
	copy(copied, seatIDs)
	p.events = append(p.events, recordedSeatEvent{
		showID:    showID,
		seatIDs:   copied,
		status:    status,
		heldUntil: heldUntil,
	})
}

func (p *stubSeatEventPublisher) snapshot() []recordedSeatEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]recordedSeatEvent, len(p.events))
	copy(out, p.events)
	return out
}

type stubPaymentRepo struct {
	paymentsByKey map[string]*domain.Payment
	lastPayload   domain.PaymentWebhookPayload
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

func (r *stubPaymentRepo) ProcessPaymentWebhook(_ context.Context, payload domain.PaymentWebhookPayload) (*domain.WebhookResult, error) {
	r.lastPayload = payload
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
		svc.WaitPendingRefunds()
		if !res.RefundRequired || len(gw.RefundCalls()) != 1 {
			t.Fatalf("expected 1 refund call, got %d", len(gw.RefundCalls()))
		}
		if locker.unlockCalls != 1 {
			t.Fatalf("expected 1 Redis UnlockAll call, got %d", locker.unlockCalls)
		}
	})

	t.Run("Razorpay payment.captured expired hold stores razorpayPaymentID and refunds it", func(t *testing.T) {
		showID := uuid.New()
		userID := uuid.New()
		seatID := uuid.New()
		p := &domain.Payment{
			ID:             uuid.New(),
			BookingID:      uuid.New(),
			IdempotencyKey: "rzp-idem-1",
			Amount:         450,
			Status:         domain.PaymentStatusRefunded,
			GatewayRef:     "order_Rzp123",
		}
		repo := &stubPaymentRepo{
			paymentsByKey: map[string]*domain.Payment{"rzp-idem-1": p},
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

		rawBody := []byte(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_Rzp999","order_id":"order_Rzp123","status":"captured"}}}}`)
		sig := signWebhookPayload(secret, rawBody)

		envelope := domain.RazorpayWebhookEnvelope{
			Event: "payment.captured",
			Payload: domain.RazorpayWebhookPayload{
				Payment: &domain.RazorpayPaymentContainer{
					Entity: domain.RazorpayPaymentEntity{
						ID:      "pay_Rzp999",
						OrderID: "order_Rzp123",
						Status:  "captured",
					},
				},
			},
		}

		res, err := svc.ProcessRazorpayWebhook(ctx, rawBody, sig, envelope)
		if err != nil {
			t.Fatalf("ProcessRazorpayWebhook failed: %v", err)
		}
		svc.WaitPendingRefunds()
		if repo.lastPayload.GatewayRef != "order_Rzp123" || repo.lastPayload.AlternateGatewayRef != "pay_Rzp999" {
			t.Fatalf("unexpected lookup payload: %+v", repo.lastPayload)
		}
		if res.Payment.GatewayRef != "pay_Rzp999" {
			t.Fatalf("expected stored GatewayRef pay_Rzp999, got %q", res.Payment.GatewayRef)
		}
		refunds := gw.RefundCalls()
		if len(refunds) != 1 || refunds[0].GatewayRef != "pay_Rzp999" || refunds[0].Amount != 450 {
			t.Fatalf("unexpected refund calls: %+v", refunds)
		}
		if locker.unlockCalls != 1 {
			t.Fatalf("expected 1 Redis UnlockAll call, got %d", locker.unlockCalls)
		}
	})

	t.Run("OutboxEventPlaced skips synchronous refund and fallback retries on transient errors", func(t *testing.T) {
		p := &domain.Payment{
			ID:             uuid.New(),
			BookingID:      uuid.New(),
			IdempotencyKey: "rzp-idem-outbox",
			Amount:         300,
			Status:         domain.PaymentStatusRefunded,
			GatewayRef:     "pay_Outbox123",
		}
		repo := &stubPaymentRepo{
			paymentsByKey: map[string]*domain.Payment{"rzp-idem-outbox": p},
			webhookRes: &domain.WebhookResult{
				Payment:           p,
				BookingStatus:     domain.BookingStatusFailed,
				RefundRequired:    true,
				OutboxEventPlaced: true,
			},
		}
		gw := payment.NewMockPaymentGateway()
		svc := NewPaymentService(repo, gw, nil, nil, secret)

		rawBody := []byte(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_Outbox123","order_id":"order_Outbox123","status":"captured"}}}}`)
		sig := signWebhookPayload(secret, rawBody)

		_, err := svc.ProcessRazorpayWebhook(ctx, rawBody, sig, domain.RazorpayWebhookEnvelope{
			Event: "payment.captured",
			Payload: domain.RazorpayWebhookPayload{
				Payment: &domain.RazorpayPaymentContainer{
					Entity: domain.RazorpayPaymentEntity{
						ID:      "pay_Outbox123",
						OrderID: "order_Outbox123",
						Status:  "captured",
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("ProcessRazorpayWebhook failed: %v", err)
		}
		svc.WaitPendingRefunds()
		if len(gw.RefundCalls()) != 0 {
			t.Fatalf("expected 0 direct gateway refund calls when OutboxEventPlaced=true, got %d", len(gw.RefundCalls()))
		}

		// Verify fallback retries recover from a transient error.
		flakyGW := &flakyRefundGateway{failFirst: 1}
		fallbackRepo := &stubPaymentRepo{
			paymentsByKey: map[string]*domain.Payment{"rzp-idem-retry": p},
			webhookRes: &domain.WebhookResult{
				Payment:           p,
				BookingStatus:     domain.BookingStatusFailed,
				RefundRequired:    true,
				OutboxEventPlaced: false,
			},
		}
		fallbackSvc := NewPaymentService(fallbackRepo, flakyGW, nil, nil, secret)
		if _, err := fallbackSvc.ProcessRazorpayWebhook(ctx, rawBody, sig, domain.RazorpayWebhookEnvelope{
			Event: "payment.captured",
			Payload: domain.RazorpayWebhookPayload{
				Payment: &domain.RazorpayPaymentContainer{
					Entity: domain.RazorpayPaymentEntity{
						ID:      "pay_Outbox123",
						OrderID: "order_Outbox123",
						Status:  "captured",
					},
				},
			},
		}); err != nil {
			t.Fatalf("fallback ProcessRazorpayWebhook failed: %v", err)
		}
		fallbackSvc.WaitPendingRefunds()
		if len(flakyGW.calls) != 2 {
			t.Fatalf("expected 2 refund attempts (1 failure + 1 retry success), got %d", len(flakyGW.calls))
		}
	})
}

type flakyRefundGateway struct {
	mu        sync.Mutex
	failFirst int
	calls     []domain.RefundRequest
}

func (g *flakyRefundGateway) InitiateCharge(context.Context, domain.ChargeRequest) (*domain.ChargeResponse, error) {
	return nil, nil
}

func (g *flakyRefundGateway) Refund(_ context.Context, req domain.RefundRequest) (*domain.RefundResponse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, req)
	if len(g.calls) <= g.failFirst {
		return nil, errors.New("transient timeout")
	}
	return &domain.RefundResponse{RefundRef: "rfnd_ok", Status: domain.PaymentStatusRefunded}, nil
}

func TestPaymentService_VerifyCheckoutCallback(t *testing.T) {
	ctx := context.Background()
	const keySecret = "rzp_svc_key_secret"
	gw := payment.NewRazorpayGateway("rzp_test_key", keySecret, "")
	svc := NewPaymentService(nil, gw, nil, nil, "")

	const orderID = "order_Cb123"
	const paymentID = "pay_Cb456"
	validSig := signWebhookPayload(keySecret, []byte(orderID+"|"+paymentID))

	resp, err := svc.VerifyCheckoutCallback(ctx, domain.CheckoutVerifyRequest{
		RazorpayOrderID:   orderID,
		RazorpayPaymentID: paymentID,
		RazorpaySignature: validSig,
	})
	if err != nil {
		t.Fatalf("expected valid callback verification, got error: %v", err)
	}
	if !resp.Verified || resp.OrderID != orderID || resp.PaymentID != paymentID {
		t.Fatalf("unexpected verify response: %+v", resp)
	}

	_, err = svc.VerifyCheckoutCallback(ctx, domain.CheckoutVerifyRequest{
		RazorpayOrderID:   orderID,
		RazorpayPaymentID: paymentID,
		RazorpaySignature: "invalid-signature",
	})
	if !errors.Is(err, domain.ErrInvalidCheckoutSignature) {
		t.Fatalf("expected ErrInvalidCheckoutSignature, got %v", err)
	}

	if _, err := svc.VerifyCheckoutCallback(ctx, domain.CheckoutVerifyRequest{RazorpayOrderID: orderID}); err == nil {
		t.Fatal("expected validation error for missing fields")
	}

	mockSvc := NewPaymentService(nil, payment.NewMockPaymentGateway(), nil, nil, "")
	if _, err := mockSvc.VerifyCheckoutCallback(ctx, domain.CheckoutVerifyRequest{
		RazorpayOrderID:   orderID,
		RazorpayPaymentID: paymentID,
		RazorpaySignature: validSig,
	}); err == nil {
		t.Fatal("expected error when active gateway does not support checkout signature verification")
	}
}

func TestPaymentService_PublishesSeatUpdatesForRazorpayWebhooks(t *testing.T) {
	ctx := context.Background()
	const secret = "rzp-seat-events-secret"
	showID := uuid.New()
	seatA := uuid.New()
	seatB := uuid.New()

	makeEnvelope := func(event, payID, orderID, status string) ([]byte, string, domain.RazorpayWebhookEnvelope) {
		env := domain.RazorpayWebhookEnvelope{
			Event: event,
			Payload: domain.RazorpayWebhookPayload{
				Payment: &domain.RazorpayPaymentContainer{
					Entity: domain.RazorpayPaymentEntity{
						ID:      payID,
						OrderID: orderID,
						Status:  status,
					},
				},
			},
		}
		raw, _ := json.Marshal(env)
		return raw, signWebhookPayload(secret, raw), env
	}

	t.Run("payment.captured confirmed publishes booked for all SeatIDs", func(t *testing.T) {
		pub := &stubSeatEventPublisher{}
		repo := &stubPaymentRepo{
			paymentsByKey: make(map[string]*domain.Payment),
			webhookRes: &domain.WebhookResult{
				Payment:       &domain.Payment{ID: uuid.New(), BookingID: uuid.New(), Status: domain.PaymentStatusSucceeded},
				BookingStatus: domain.BookingStatusConfirmed,
				ShowID:        showID,
				SeatIDs:       []uuid.UUID{seatA, seatB},
			},
		}
		svc := NewPaymentService(repo, payment.NewMockPaymentGateway(), nil, nil, secret)
		svc.SetSeatEventPublisher(pub)

		raw, sig, env := makeEnvelope("payment.captured", "pay_1", "order_1", "captured")
		if _, err := svc.ProcessRazorpayWebhook(ctx, raw, sig, env); err != nil {
			t.Fatalf("ProcessRazorpayWebhook failed: %v", err)
		}

		events := pub.snapshot()
		if len(events) != 1 || events[0].showID != showID || events[0].status != "booked" || len(events[0].seatIDs) != 2 || events[0].heldUntil != nil {
			t.Fatalf("unexpected published events: %+v", events)
		}
	})

	t.Run("payment.failed publishes available only for ReleasedSeatIDs", func(t *testing.T) {
		pub := &stubSeatEventPublisher{}
		repo := &stubPaymentRepo{
			paymentsByKey: make(map[string]*domain.Payment),
			webhookRes: &domain.WebhookResult{
				Payment:         &domain.Payment{ID: uuid.New(), BookingID: uuid.New(), Status: domain.PaymentStatusFailed},
				BookingStatus:   domain.BookingStatusFailed,
				ShowID:          showID,
				SeatIDs:         []uuid.UUID{seatA, seatB},
				ReleasedSeatIDs: []uuid.UUID{seatA},
			},
		}
		svc := NewPaymentService(repo, payment.NewMockPaymentGateway(), nil, nil, secret)
		svc.SetSeatEventPublisher(pub)

		raw, sig, env := makeEnvelope("payment.failed", "pay_2", "order_2", "failed")
		if _, err := svc.ProcessRazorpayWebhook(ctx, raw, sig, env); err != nil {
			t.Fatalf("ProcessRazorpayWebhook failed: %v", err)
		}

		events := pub.snapshot()
		if len(events) != 1 || events[0].status != "available" || len(events[0].seatIDs) != 1 || events[0].seatIDs[0] != seatA {
			t.Fatalf("unexpected published events: %+v", events)
		}
	})

	t.Run("expired-hold rollback skips publish when ReleasedSeatIDs is empty", func(t *testing.T) {
		pub := &stubSeatEventPublisher{}
		repo := &stubPaymentRepo{
			paymentsByKey: make(map[string]*domain.Payment),
			webhookRes: &domain.WebhookResult{
				Payment:           &domain.Payment{ID: uuid.New(), BookingID: uuid.New(), Status: domain.PaymentStatusRefunded},
				BookingStatus:     domain.BookingStatusFailed,
				ShowID:            showID,
				SeatIDs:           []uuid.UUID{seatA},
				ReleasedSeatIDs:   nil,
				RefundRequired:    true,
				OutboxEventPlaced: true,
			},
		}
		svc := NewPaymentService(repo, payment.NewMockPaymentGateway(), nil, nil, secret)
		svc.SetSeatEventPublisher(pub)

		raw, sig, env := makeEnvelope("payment.captured", "pay_3", "order_3", "captured")
		if _, err := svc.ProcessRazorpayWebhook(ctx, raw, sig, env); err != nil {
			t.Fatalf("ProcessRazorpayWebhook failed: %v", err)
		}

		if events := pub.snapshot(); len(events) != 0 {
			t.Fatalf("expected 0 published events when ReleasedSeatIDs is empty, got %+v", events)
		}
	})
}

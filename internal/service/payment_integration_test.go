package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/payment"
	"movie-booking-system/internal/repository"
	"movie-booking-system/internal/worker"
)

func openPaymentTestPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()

	connStr := os.Getenv("TEST_DATABASE_URL")
	if connStr == "" {
		_ = godotenv.Load("../../.env")
		host := os.Getenv("DB_HOST")
		port := os.Getenv("DB_PORT")
		user := os.Getenv("DB_USER")
		pass := os.Getenv("DB_PASSWORD")
		name := os.Getenv("DB_NAME")
		ssl := os.Getenv("DB_SSLMODE")
		if host == "" || port == "" || user == "" || name == "" {
			t.Skip("database configuration not found")
		}
		if ssl == "" {
			ssl = "disable"
		}
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(user, pass),
			Host:   net.JoinHostPort(host, port),
			Path:   name,
		}
		q := u.Query()
		q.Set("sslmode", ssl)
		u.RawQuery = q.Encode()
		connStr = u.String()
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Skipf("skipping test; failed to create pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("skipping test; PostgreSQL unavailable: %v", err)
	}
	return pool
}

func signWebhookPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestPaymentAndWebhookFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping PostgreSQL payment & outbox integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool := openPaymentTestPool(t, ctx)
	defer pool.Close()

	env := seedConcurrencyTestData(t, ctx, pool)

	const webhookSecret = "slice11-webhook-secret"
	bookingRepo := repository.NewBookingRepo(pool)
	bookingSvc := NewBookingService(bookingRepo, nil, nil)
	paymentRepo := repository.NewPaymentRepo(pool)

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM outbox_events WHERE payload->>'show_id' = $1`, env.showID.String())
		_, _ = pool.Exec(cleanCtx, `DELETE FROM payments WHERE booking_id IN (SELECT id FROM bookings WHERE show_id = $1)`, env.showID)
	})

	t.Run("IdempotentPaymentAndWebhookConfirmWithOutbox", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `DELETE FROM payments WHERE booking_id IN (SELECT id FROM bookings WHERE show_id = $1)`, env.showID); err != nil {
			t.Fatalf("clean payments: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM bookings WHERE show_id = $1`, env.showID); err != nil {
			t.Fatalf("clean bookings: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE show_seats SET status = 'available', held_by = NULL, held_until = NULL WHERE show_id = $1`, env.showID); err != nil {
			t.Fatalf("reset show_seats: %v", err)
		}

		gw := payment.NewMockPaymentGateway()
		paySvc := NewPaymentService(paymentRepo, gw, nil, nil, webhookSecret)

		user1 := env.userIDs[0]
		booking, err := bookingSvc.HoldSeats(ctx, user1, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("HoldSeats failed: %v", err)
		}

		// 10 concurrent retries with the exact same Idempotency-Key must produce 1 payment row.
		idemKey := "idem-confirm-" + uuid.NewString()
		var wg sync.WaitGroup
		wg.Add(10)
		payments := make([]*domain.Payment, 10)
		for i := 0; i < 10; i++ {
			idx := i
			go func() {
				defer wg.Done()
				p, _, err := paySvc.InitiatePayment(ctx, user1, booking.ID, idemKey)
				if err != nil {
					t.Errorf("InitiatePayment %d failed: %v", idx, err)
					return
				}
				payments[idx] = p
			}()
		}
		wg.Wait()

		if t.Failed() || payments[0] == nil {
			t.Fatalf("one or more concurrent InitiatePayment calls failed")
		}
		firstID := payments[0].ID
		for i, p := range payments {
			if p == nil || p.ID != firstID {
				t.Fatalf("payment %d mismatched first ID %s: %+v", i, firstID, p)
			}
		}
		if got := len(gw.ChargeCalls()); got != 1 {
			t.Fatalf("expected 1 gateway charge call across 10 retries, got %d", got)
		}

		// Valid HMAC webhook confirms booking and creates 1 PENDING outbox event atomically.
		payload := domain.PaymentWebhookPayload{
			PaymentID: firstID,
			Status:    domain.PaymentStatusSucceeded,
		}
		rawBody, _ := json.Marshal(payload)
		sig := signWebhookPayload(webhookSecret, rawBody)

		res, err := paySvc.ProcessWebhook(ctx, rawBody, sig, payload)
		if err != nil {
			t.Fatalf("ProcessWebhook failed: %v", err)
		}
		if res.BookingStatus != domain.BookingStatusConfirmed || !res.OutboxEventPlaced || res.AlreadyProcessed {
			t.Fatalf("unexpected webhook result: %+v", res)
		}

		// Duplicate webhook delivery must be idempotent (no duplicate outbox row).
		dupRes, err := paySvc.ProcessWebhook(ctx, rawBody, sig, payload)
		if err != nil {
			t.Fatalf("duplicate ProcessWebhook failed: %v", err)
		}
		if !dupRes.AlreadyProcessed || dupRes.OutboxEventPlaced {
			t.Fatalf("expected AlreadyProcessed=true and OutboxEventPlaced=false on duplicate, got %+v", dupRes)
		}

		var outboxCount int
		if err := pool.QueryRow(
			ctx,
			`SELECT COUNT(*) FROM outbox_events WHERE event_type = 'BookingConfirmed' AND payload->>'booking_id' = $1`,
			booking.ID.String(),
		).Scan(&outboxCount); err != nil {
			t.Fatalf("count outbox events: %v", err)
		}
		if outboxCount != 1 {
			t.Fatalf("expected exactly 1 BookingConfirmed outbox row, got %d", outboxCount)
		}
	})

	t.Run("ExpiredHoldMidPaymentTriggersFailedBookingAndRefund", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `DELETE FROM payments WHERE booking_id IN (SELECT id FROM bookings WHERE show_id = $1)`, env.showID); err != nil {
			t.Fatalf("clean payments: %v", err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM bookings WHERE show_id = $1`, env.showID); err != nil {
			t.Fatalf("clean bookings: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE show_seats SET status = 'available', held_by = NULL, held_until = NULL WHERE show_id = $1`, env.showID); err != nil {
			t.Fatalf("reset show_seats: %v", err)
		}

		gw := payment.NewMockPaymentGateway()
		paySvc := NewPaymentService(paymentRepo, gw, nil, nil, webhookSecret)

		user1 := env.userIDs[0]
		booking, err := bookingSvc.HoldSeats(ctx, user1, env.showID, []uuid.UUID{env.seatF6})
		if err != nil {
			t.Fatalf("HoldSeats failed: %v", err)
		}

		idemKey := "idem-expired-" + uuid.NewString()
		p, created, err := paySvc.InitiatePayment(ctx, user1, booking.ID, idemKey)
		if err != nil || !created {
			t.Fatalf("InitiatePayment failed: created=%v err=%v", created, err)
		}

		// Simulate seat hold expiring mid-payment before webhook arrives.
		if _, err := pool.Exec(
			ctx,
			`UPDATE show_seats SET held_until = now() - interval '2 minutes' WHERE show_id = $1 AND seat_id = $2`,
			env.showID, env.seatF6,
		); err != nil {
			t.Fatalf("expire seat hold in DB: %v", err)
		}

		payload := domain.PaymentWebhookPayload{
			PaymentID: p.ID,
			Status:    domain.PaymentStatusSucceeded,
		}
		rawBody, _ := json.Marshal(payload)
		sig := signWebhookPayload(webhookSecret, rawBody)

		// Invalid signature must fail before touching DB.
		if _, err := paySvc.ProcessWebhook(ctx, rawBody, "invalid-sig", payload); !errors.Is(err, domain.ErrInvalidWebhookSignature) {
			t.Fatalf("expected ErrInvalidWebhookSignature, got %v", err)
		}

		res, err := paySvc.ProcessWebhook(ctx, rawBody, sig, payload)
		if err != nil {
			t.Fatalf("ProcessWebhook expired hold failed: %v", err)
		}
		if res.BookingStatus != domain.BookingStatusFailed || res.Payment.Status != domain.PaymentStatusRefunded || !res.RefundRequired || !res.OutboxEventPlaced {
			t.Fatalf("expected FAILED booking, REFUNDED payment, and OutboxEventPlaced=true, got %+v", res)
		}

		// Run OutboxRelay to process the durable RefundRequested event.
		relay := worker.NewOutboxRelay(pool, worker.NewNotificationHandlerWithGateway(gw), 2)
		relayCtx, relayCancel := context.WithCancel(ctx)
		var relayWg sync.WaitGroup
		relayWg.Add(1)
		go func() {
			defer relayWg.Done()
			relay.Start(relayCtx)
		}()

		refundCountForPayment := func() int {
			cnt := 0
			for _, c := range gw.RefundCalls() {
				if c.PaymentID == p.ID {
					cnt++
				}
			}
			return cnt
		}

		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && refundCountForPayment() == 0 {
			time.Sleep(50 * time.Millisecond)
		}

		// Duplicate webhook must NOT trigger a second refund.
		dupRes, err := paySvc.ProcessWebhook(ctx, rawBody, sig, payload)
		if err != nil {
			t.Fatalf("duplicate ProcessWebhook failed: %v", err)
		}
		time.Sleep(700 * time.Millisecond)
		relayCancel()
		relayWg.Wait()

		if !dupRes.AlreadyProcessed || refundCountForPayment() != 1 {
			t.Fatalf("expected duplicate webhook not to re-refund: dupRes=%+v refunds=%d", dupRes, refundCountForPayment())
		}
	})
}

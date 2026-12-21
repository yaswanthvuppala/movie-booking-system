package service_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/handler"
	"movie-booking-system/internal/lock"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/payment"
	"movie-booking-system/internal/repository"
	"movie-booking-system/internal/service"
	"movie-booking-system/internal/worker"
)

type webhookTestEnv struct {
	pool      *pgxpool.Pool
	rdb       *redis.Client
	partnerID uuid.UUID
	movieID   uuid.UUID
	theatreID uuid.UUID
	screenID  uuid.UUID
	showID    uuid.UUID
	seatF7    uuid.UUID
	user1     *domain.User
	user1Tok  string
	user2     *domain.User
	user2Tok  string
}

func setupWebhookTestEnv(t *testing.T, ctx context.Context) *webhookTestEnv {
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
		t.Skipf("skipping test; failed to create pgx pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("skipping test; PostgreSQL unavailable: %v", err)
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6380"
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         redisAddr,
		PoolSize:     32,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		pool.Close()
		t.Skipf("skipping test; Redis unavailable at %s: %v", redisAddr, err)
	}

	tag := uuid.NewString()[:8]
	env := &webhookTestEnv{
		pool:      pool,
		rdb:       rdb,
		partnerID: uuid.New(),
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO users (id, name, email, password_hash, role) VALUES ($1, 'Webhook Partner', $2, 'unused', 'PARTNER')`,
		env.partnerID,
		fmt.Sprintf("wh_partner_%s@test.local", tag),
	); err != nil {
		t.Fatalf("seed partner: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO movies (title, duration_minutes, language) VALUES ($1, 120, 'English') RETURNING id`,
		"Webhook Test Movie "+tag,
	).Scan(&env.movieID); err != nil {
		t.Fatalf("seed movie: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO theatres (partner_id, name, address, city, status) VALUES ($1, $2, 'Addr', 'Bangalore', 'ACTIVE') RETURNING id`,
		env.partnerID,
		"Webhook Theatre "+tag,
	).Scan(&env.theatreID); err != nil {
		t.Fatalf("seed theatre: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO screens (theatre_id, screen_name) VALUES ($1, 'Screen 1') RETURNING id`,
		env.theatreID,
	).Scan(&env.screenID); err != nil {
		t.Fatalf("seed screen: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO seats (screen_id, row_label, seat_number, seat_type) VALUES ($1, 'F', 7, 'premium') RETURNING id`,
		env.screenID,
	).Scan(&env.seatF7); err != nil {
		t.Fatalf("seed seat F7: %v", err)
	}

	start := time.Now().UTC().Add(24 * time.Hour)
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO shows (movie_id, screen_id, start_time, end_time) VALUES ($1, $2, $3, $4) RETURNING id`,
		env.movieID, env.screenID, start, start.Add(2*time.Hour),
	).Scan(&env.showID); err != nil {
		t.Fatalf("seed show: %v", err)
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO show_seats (show_id, screen_id, seat_id, status, price) VALUES ($1, $2, $3, 'available', 350.00)`,
		env.showID, env.screenID, env.seatF7,
	); err != nil {
		t.Fatalf("seed show_seat: %v", err)
	}

	userRepo := repository.NewUserRepo(pool)
	authSvc := service.NewAuthService(userRepo, "webhook-test-jwt-secret")
	var err1, err2 error
	env.user1, env.user1Tok, err1 = authSvc.Register(ctx, "User One", fmt.Sprintf("wh_u1_%s@test.local", tag), "password123", domain.RoleCustomer)
	env.user2, env.user2Tok, err2 = authSvc.Register(ctx, "User Two", fmt.Sprintf("wh_u2_%s@test.local", tag), "password123", domain.RoleCustomer)
	if err1 != nil || err2 != nil {
		t.Fatalf("seed customer users failed: err1=%v err2=%v", err1, err2)
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()

		_, _ = pool.Exec(cleanCtx, `DELETE FROM outbox_events WHERE payload->>'show_id' = $1`, env.showID.String())
		_, _ = pool.Exec(cleanCtx, `DELETE FROM payments WHERE booking_id IN (SELECT id FROM bookings WHERE show_id = $1)`, env.showID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bookings WHERE show_id = $1`, env.showID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM show_seats WHERE show_id = $1`, env.showID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM shows WHERE id = $1`, env.showID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM theatres WHERE id = $1`, env.theatreID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM movies WHERE id = $1`, env.movieID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id IN ($1, $2, $3)`, env.partnerID, env.user1.ID, env.user2.ID)
		_ = rdb.Del(cleanCtx, fmt.Sprintf("seat:%s:%s", env.showID, env.seatF7), fmt.Sprintf("seatmap:%s", env.showID)).Err()

		_ = rdb.Close()
		pool.Close()
	})

	return env
}

func resetSeatAndPayments(t *testing.T, ctx context.Context, env *webhookTestEnv) {
	t.Helper()
	if _, err := env.pool.Exec(ctx, `DELETE FROM outbox_events WHERE payload->>'show_id' = $1`, env.showID.String()); err != nil {
		t.Fatalf("clear outbox: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `DELETE FROM payments WHERE booking_id IN (SELECT id FROM bookings WHERE show_id = $1)`, env.showID); err != nil {
		t.Fatalf("clear payments: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `DELETE FROM bookings WHERE show_id = $1`, env.showID); err != nil {
		t.Fatalf("clear bookings: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE show_seats SET status = 'available', held_by = NULL, held_until = NULL WHERE show_id = $1`, env.showID); err != nil {
		t.Fatalf("reset show_seats: %v", err)
	}
	_ = env.rdb.Del(ctx, fmt.Sprintf("seat:%s:%s", env.showID, env.seatF7), fmt.Sprintf("seatmap:%s", env.showID)).Err()
}

func computeHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestPaymentWebhookSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping PostgreSQL + Redis payment webhook integration suite in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	env := setupWebhookTestEnv(t, ctx)

	const webhookSecret = "integration-webhook-secret"
	userRepo := repository.NewUserRepo(env.pool)
	authSvc := service.NewAuthService(userRepo, "webhook-test-jwt-secret")
	bookingRepo := repository.NewBookingRepo(env.pool)
	paymentRepo := repository.NewPaymentRepo(env.pool)
	locker := lock.NewRedisSeatLockProvider(env.rdb)
	gw := payment.NewMockPaymentGateway()

	bookingSvc := service.NewBookingService(bookingRepo, locker, env.rdb)
	paymentSvc := service.NewPaymentService(paymentRepo, gw, locker, env.rdb, webhookSecret)
	paymentHandler := handler.NewPaymentHandler(paymentSvc)

	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/bookings/{id}/payment",
		middleware.RequireAuth(authSvc)(middleware.RequireRoles(domain.RoleCustomer)(http.HandlerFunc(paymentHandler.InitiatePayment))),
	)
	mux.HandleFunc("POST /api/v1/webhooks/payment", paymentHandler.HandleWebhook)
	mux.HandleFunc("POST /api/v1/webhooks/razorpay", paymentHandler.HandleRazorpayWebhook)

	t.Run("1_DuplicateIdempotencyKeyCreatesSingleDBRow", func(t *testing.T) {
		resetSeatAndPayments(t, ctx, env)

		booking, err := bookingSvc.HoldSeats(ctx, env.user1.ID, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("HoldSeats failed: %v", err)
		}

		idemKey := "dup-idem-" + uuid.NewString()
		chargesBefore := len(gw.ChargeCalls())

		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/"+booking.ID.String()+"/payment", nil)
		req1.Header.Set("Authorization", "Bearer "+env.user1Tok)
		req1.Header.Set("Idempotency-Key", idemKey)
		rec1 := httptest.NewRecorder()
		mux.ServeHTTP(rec1, req1)
		if rec1.Code != http.StatusCreated {
			t.Fatalf("expected 201 Created, got %d: %s", rec1.Code, rec1.Body.String())
		}

		req2 := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/"+booking.ID.String()+"/payment", nil)
		req2.Header.Set("Authorization", "Bearer "+env.user1Tok)
		req2.Header.Set("Idempotency-Key", idemKey)
		rec2 := httptest.NewRecorder()
		mux.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("expected 200 OK on duplicate key, got %d: %s", rec2.Code, rec2.Body.String())
		}

		var paymentRowCount int
		if err := env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payments WHERE idempotency_key = $1`, idemKey).Scan(&paymentRowCount); err != nil {
			t.Fatalf("count payments: %v", err)
		}
		if paymentRowCount != 1 {
			t.Fatalf("expected exactly 1 DB row in payments, got %d", paymentRowCount)
		}
		if got := len(gw.ChargeCalls()) - chargesBefore; got != 1 {
			t.Fatalf("expected 1 gateway charge call, got %d", got)
		}
	})

	t.Run("2_FiveConcurrentIdenticalWebhooksProduceOneConfirmAndOneOutboxRow", func(t *testing.T) {
		resetSeatAndPayments(t, ctx, env)

		booking, err := bookingSvc.HoldSeats(ctx, env.user1.ID, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("HoldSeats failed: %v", err)
		}

		p, _, err := paymentSvc.InitiatePayment(ctx, env.user1.ID, booking.ID, "conc-wh-"+uuid.NewString())
		if err != nil {
			t.Fatalf("InitiatePayment failed: %v", err)
		}

		rawBody, _ := json.Marshal(domain.PaymentWebhookPayload{
			PaymentID: p.ID,
			Status:    domain.PaymentStatusSucceeded,
		})
		sig := computeHMAC(webhookSecret, rawBody)

		const webhooks = 5
		var okCount int32
		var firstProcessedCount int32
		startCh := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(webhooks)

		for i := 0; i < webhooks; i++ {
			go func() {
				defer wg.Done()
				<-startCh

				req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payment", bytes.NewReader(rawBody))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Webhook-Signature", sig)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Errorf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
					return
				}
				atomic.AddInt32(&okCount, 1)

				var res domain.WebhookResult
				if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
					t.Errorf("unmarshal webhook response: %v", err)
					return
				}
				if !res.AlreadyProcessed && res.OutboxEventPlaced {
					atomic.AddInt32(&firstProcessedCount, 1)
				}
			}()
		}

		close(startCh)
		wg.Wait()

		if got := atomic.LoadInt32(&okCount); got != webhooks {
			t.Fatalf("expected all %d webhooks to return 200 OK, got %d", webhooks, got)
		}
		if got := atomic.LoadInt32(&firstProcessedCount); got != 1 {
			t.Fatalf("expected exactly 1 webhook to place outbox event, got %d", got)
		}

		var bookingStatus string
		if err := env.pool.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, booking.ID).Scan(&bookingStatus); err != nil {
			t.Fatalf("query booking status: %v", err)
		}
		if bookingStatus != domain.BookingStatusConfirmed {
			t.Fatalf("expected booking status CONFIRMED, got %s", bookingStatus)
		}

		var outboxCount int
		if err := env.pool.QueryRow(
			ctx,
			`SELECT COUNT(*) FROM outbox_events WHERE event_type = 'BookingConfirmed' AND payload->>'booking_id' = $1`,
			booking.ID.String(),
		).Scan(&outboxCount); err != nil {
			t.Fatalf("count outbox rows: %v", err)
		}
		if outboxCount != 1 {
			t.Fatalf("expected exactly 1 BookingConfirmed row in outbox_events, got %d", outboxCount)
		}
	})

	t.Run("3_InvalidHMACWebhookReturns401Unauthorized", func(t *testing.T) {
		rawBody := []byte(`{"payment_id":"00000000-0000-0000-0000-000000000001","status":"SUCCEEDED"}`)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payment", bytes.NewReader(rawBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Webhook-Signature", "sha256=00112233445566778899aabbccddeeff")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("4_MidPaymentLockExpiryRefundsUser1AndAllowsUser2ToConfirmF7", func(t *testing.T) {
		resetSeatAndPayments(t, ctx, env)

		// User 1 holds F7 and initiates payment.
		booking1, err := bookingSvc.HoldSeats(ctx, env.user1.ID, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("user 1 HoldSeats failed: %v", err)
		}
		payment1, _, err := paymentSvc.InitiatePayment(ctx, env.user1.ID, booking1.ID, "expiry-race-"+uuid.NewString())
		if err != nil {
			t.Fatalf("user 1 InitiatePayment failed: %v", err)
		}

		// Simulate User 1's lock expiring in both Redis and PostgreSQL.
		if err := env.rdb.Del(ctx, fmt.Sprintf("seat:%s:%s", env.showID, env.seatF7)).Err(); err != nil {
			t.Fatalf("expire Redis lock: %v", err)
		}
		if _, err := env.pool.Exec(
			ctx,
			`UPDATE show_seats SET held_until = now() - interval '2 minutes' WHERE show_id = $1 AND seat_id = $2`,
			env.showID, env.seatF7,
		); err != nil {
			t.Fatalf("expire PostgreSQL hold: %v", err)
		}

		// User 2 locks F7 before User 1's delayed webhook arrives.
		booking2, err := bookingSvc.HoldSeats(ctx, env.user2.ID, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("user 2 HoldSeats failed: %v", err)
		}

		refundsBefore := len(gw.RefundCalls())

		// Subscribe to verify User 1's late webhook does NOT falsely emit "available" for F7 while User 2 holds it.
		channel := service.SeatUpdatesChannel(env.showID)
		pubsub := env.rdb.Subscribe(ctx, channel)
		defer func() {
			_ = pubsub.Unsubscribe(context.Background(), channel)
			_ = pubsub.Close()
		}()
		if _, err := pubsub.Receive(ctx); err != nil {
			t.Fatalf("subscribe ack failed: %v", err)
		}
		msgCh := pubsub.Channel()

		// User 1's SUCCEEDED webhook arrives late.
		rawBody, _ := json.Marshal(domain.PaymentWebhookPayload{
			PaymentID: payment1.ID,
			Status:    domain.PaymentStatusSucceeded,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payment", bytes.NewReader(rawBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Webhook-Signature", computeHMAC(webhookSecret, rawBody))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK on late webhook, got %d: %s", rec.Code, rec.Body.String())
		}

		select {
		case msg := <-msgCh:
			t.Fatalf("unexpected seat_update event emitted while User 2 holds F7: %s", msg.Payload)
		case <-time.After(150 * time.Millisecond):
		}

		// Assert User 1's booking is FAILED, payment is REFUNDED, and gateway Refund was triggered.
		var b1Status, p1Status string
		if err := env.pool.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, booking1.ID).Scan(&b1Status); err != nil {
			t.Fatalf("query booking1 status: %v", err)
		}
		if err := env.pool.QueryRow(ctx, `SELECT status FROM payments WHERE id = $1`, payment1.ID).Scan(&p1Status); err != nil {
			t.Fatalf("query payment1 status: %v", err)
		}
		if b1Status != domain.BookingStatusFailed {
			t.Fatalf("expected user 1 booking status FAILED, got %s", b1Status)
		}
		if p1Status != domain.PaymentStatusRefunded {
			t.Fatalf("expected user 1 payment status REFUNDED, got %s", p1Status)
		}

		// Start OutboxRelay to process the RefundRequested outbox event asynchronously.
		relay := worker.NewOutboxRelay(env.pool, worker.NewNotificationHandlerWithGateway(gw), 2)
		relayCtx, relayCancel := context.WithCancel(ctx)
		var relayWg sync.WaitGroup
		relayWg.Add(1)
		go func() {
			defer relayWg.Done()
			relay.Start(relayCtx)
		}()

		refundMatched := false
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			calls := gw.RefundCalls()
			for i := refundsBefore; i < len(calls); i++ {
				if calls[i].PaymentID == payment1.ID {
					refundMatched = true
					break
				}
			}
			if refundMatched {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		relayCancel()
		relayWg.Wait()

		if !refundMatched {
			t.Fatalf("expected OutboxRelay to trigger gateway refund for payment %s", payment1.ID)
		}

		// Assert User 2 can still confirm F7!
		confirmed2, err := bookingSvc.ConfirmBooking(ctx, env.user2.ID, booking2.ID)
		if err != nil {
			t.Fatalf("user 2 ConfirmBooking failed: %v", err)
		}
		if confirmed2.Status != domain.BookingStatusConfirmed {
			t.Fatalf("expected user 2 booking status CONFIRMED, got %s", confirmed2.Status)
		}

		var f7Status string
		if err := env.pool.QueryRow(
			ctx,
			`SELECT status FROM show_seats WHERE show_id = $1 AND seat_id = $2`,
			env.showID, env.seatF7,
		).Scan(&f7Status); err != nil {
			t.Fatalf("query F7 status: %v", err)
		}
		if f7Status != "booked" {
			t.Fatalf("expected seat F7 status booked, got %s", f7Status)
		}
	})

	t.Run("5_RazorpayCapturedAndFailedPublishSeatUpdates", func(t *testing.T) {
		channel := service.SeatUpdatesChannel(env.showID)
		cacheKey := fmt.Sprintf("seatmap:%s", env.showID)
		pubsub := env.rdb.Subscribe(ctx, channel)
		defer func() {
			_ = pubsub.Unsubscribe(context.Background(), channel)
			_ = pubsub.Close()
		}()
		if _, err := pubsub.Receive(ctx); err != nil {
			t.Fatalf("subscribe ack failed: %v", err)
		}
		msgCh := pubsub.Channel()

		drainMessages := func() {
			for {
				select {
				case <-msgCh:
				default:
					return
				}
			}
		}

		cases := []struct {
			name       string
			event      string
			orderID    string
			paymentID  string
			rzpStatus  string
			wantStatus string
		}{
			{
				name:       "payment.captured",
				event:      "payment.captured",
				orderID:    "order_PubCap_" + uuid.NewString()[:8],
				paymentID:  "pay_PubCap_" + uuid.NewString()[:8],
				rzpStatus:  "captured",
				wantStatus: "booked",
			},
			{
				name:       "payment.failed",
				event:      "payment.failed",
				orderID:    "order_PubFail_" + uuid.NewString()[:8],
				paymentID:  "pay_PubFail_" + uuid.NewString()[:8],
				rzpStatus:  "failed",
				wantStatus: "available",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				resetSeatAndPayments(t, ctx, env)

				booking, err := bookingSvc.HoldSeats(ctx, env.user1.ID, env.showID, []uuid.UUID{env.seatF7})
				if err != nil {
					t.Fatalf("HoldSeats failed: %v", err)
				}
				p, _, err := paymentSvc.InitiatePayment(ctx, env.user1.ID, booking.ID, "rzp-sse-"+uuid.NewString())
				if err != nil {
					t.Fatalf("InitiatePayment failed: %v", err)
				}
				if _, err := paymentRepo.UpdateGatewayRef(ctx, p.ID, tc.orderID); err != nil {
					t.Fatalf("UpdateGatewayRef failed: %v", err)
				}

				// Ignore the "held" message emitted by HoldSeats above.
				time.Sleep(50 * time.Millisecond)
				drainMessages()

				if err := env.rdb.Set(ctx, cacheKey, `[]`, time.Minute).Err(); err != nil {
					t.Fatalf("seed seatmap cache: %v", err)
				}

				rawBody, _ := json.Marshal(domain.RazorpayWebhookEnvelope{
					Event: tc.event,
					Payload: domain.RazorpayWebhookPayload{
						Payment: &domain.RazorpayPaymentContainer{
							Entity: domain.RazorpayPaymentEntity{
								ID:      tc.paymentID,
								OrderID: tc.orderID,
								Status:  tc.rzpStatus,
							},
						},
					},
				})

				req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/razorpay", bytes.NewReader(rawBody))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Razorpay-Signature", computeHMAC(webhookSecret, rawBody))
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200 OK for %s webhook, got %d: %s", tc.event, rec.Code, rec.Body.String())
				}

				exists, err := env.rdb.Exists(ctx, cacheKey).Result()
				if err != nil {
					t.Fatalf("check cache invalidation: %v", err)
				}
				if exists != 0 {
					t.Fatalf("expected seatmap cache %s to be deleted after %s", cacheKey, tc.event)
				}

				select {
				case msg := <-msgCh:
					var evt service.SeatUpdateEvent
					if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
						t.Fatalf("unmarshal event: %v", err)
					}
					if evt.ShowID != env.showID || evt.Status != tc.wantStatus || len(evt.SeatIDs) != 1 || evt.SeatIDs[0] != env.seatF7 || evt.HeldUntil != nil {
						t.Fatalf("unexpected %s event: %+v", tc.event, evt)
					}
				case <-time.After(2 * time.Second):
					t.Fatalf("timed out waiting for %s seat_update event", tc.event)
				}
			})
		}
	})
}

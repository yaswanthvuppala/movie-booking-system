package worker

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"movie-booking-system/internal/domain"
)

func TestNotificationHandler_IdempotencyAndValidation(t *testing.T) {
	ctx := context.Background()
	h := NewNotificationHandler()

	bookingEventID := uuid.New()
	bookingPayload, _ := json.Marshal(map[string]any{
		"booking_id": uuid.New(),
		"user_id":    uuid.New(),
		"show_id":    uuid.New(),
	})

	ev := domain.OutboxEvent{
		ID:        bookingEventID,
		EventType: domain.OutboxEventBookingConfirmed,
		Payload:   bookingPayload,
	}

	if err := h.Handle(ctx, ev); err != nil {
		t.Fatalf("first BookingConfirmed Handle failed: %v", err)
	}
	if !h.HasProcessed(bookingEventID) {
		t.Fatalf("expected event %s to be marked processed", bookingEventID)
	}
	// Duplicate call must succeed idempotently.
	if err := h.Handle(ctx, ev); err != nil {
		t.Fatalf("duplicate BookingConfirmed Handle failed: %v", err)
	}

	refundEventID := uuid.New()
	refundPayload, _ := json.Marshal(map[string]any{
		"booking_id":   uuid.New(),
		"payment_id":   uuid.New(),
		"total_amount": 350.0,
		"reason":       "seat_lock_expired",
	})
	if err := h.Handle(ctx, domain.OutboxEvent{
		ID:        refundEventID,
		EventType: domain.OutboxEventRefundRequested,
		Payload:   refundPayload,
	}); err != nil {
		t.Fatalf("RefundRequested Handle failed: %v", err)
	}
	if !h.HasProcessed(refundEventID) {
		t.Fatalf("expected refund event %s to be marked processed", refundEventID)
	}

	// Unsupported event type must fail so retry/dead-letter can trigger.
	if err := h.Handle(ctx, domain.OutboxEvent{
		ID:        uuid.New(),
		EventType: "UnknownEvent",
		Payload:   []byte(`{}`),
	}); err == nil {
		t.Fatalf("expected error for unsupported event type")
	}
}

func openOutboxTestPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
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

type failingHandler struct {
	calls atomic.Int32
}

func (f *failingHandler) Handle(context.Context, domain.OutboxEvent) error {
	f.calls.Add(1)
	return errors.New("simulated downstream failure")
}

func TestOutboxRelay_PublishAndDeadLetterLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping PostgreSQL outbox relay integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool := openOutboxTestPool(t, ctx)
	defer pool.Close()

	t.Run("PublishesBookingConfirmedAndRefundRequestedWithWorkerPool", func(t *testing.T) {
		var insertedIDs []uuid.UUID
		t.Cleanup(func() {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cleanCancel()
			for _, id := range insertedIDs {
				_, _ = pool.Exec(cleanCtx, `DELETE FROM outbox_events WHERE id = $1`, id)
			}
		})

		for i := 0; i < 6; i++ {
			eventType := domain.OutboxEventBookingConfirmed
			if i%2 == 1 {
				eventType = domain.OutboxEventRefundRequested
			}
			payload, _ := json.Marshal(map[string]any{
				"booking_id":   uuid.New(),
				"payment_id":   uuid.New(),
				"user_id":      uuid.New(),
				"show_id":      uuid.New(),
				"total_amount": 250.0,
			})
			var id uuid.UUID
			if err := pool.QueryRow(
				ctx,
				`INSERT INTO outbox_events (event_type, payload, status) VALUES ($1, $2::jsonb, 'PENDING') RETURNING id`,
				eventType, string(payload),
			).Scan(&id); err != nil {
				t.Fatalf("insert outbox event %d: %v", i, err)
			}
			insertedIDs = append(insertedIDs, id)
		}

		handler := NewNotificationHandler()
		relay := NewOutboxRelay(pool, handler, 4)
		relay.pollInterval = 50 * time.Millisecond

		relayCtx, relayCancel := context.WithCancel(ctx)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			relay.Start(relayCtx)
		}()

		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var pendingCount int
			if err := pool.QueryRow(
				ctx,
				`SELECT COUNT(*) FROM outbox_events WHERE id = ANY($1::uuid[]) AND status <> 'PUBLISHED'`,
				insertedIDs,
			).Scan(&pendingCount); err != nil {
				t.Fatalf("check outbox statuses: %v", err)
			}
			if pendingCount == 0 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}

		relayCancel()
		wg.Wait()

		for _, id := range insertedIDs {
			var status string
			var publishedAt *time.Time
			if err := pool.QueryRow(
				ctx,
				`SELECT status, published_at FROM outbox_events WHERE id = $1`,
				id,
			).Scan(&status, &publishedAt); err != nil {
				t.Fatalf("verify event %s: %v", id, err)
			}
			if status != domain.OutboxStatusPublished || publishedAt == nil {
				t.Fatalf("expected event %s PUBLISHED with published_at, got status=%s published_at=%v", id, status, publishedAt)
			}
			if !handler.HasProcessed(id) {
				t.Fatalf("expected NotificationHandler to have processed event %s", id)
			}
		}
	})

	t.Run("MovesToDeadLetterAfterFiveFailedAttempts", func(t *testing.T) {
		var eventID uuid.UUID
		if err := pool.QueryRow(
			ctx,
			`INSERT INTO outbox_events (event_type, payload, status)
			 VALUES ('BookingConfirmed', '{"booking_id":"00000000-0000-0000-0000-000000000001"}'::jsonb, 'PENDING')
			 RETURNING id`,
		).Scan(&eventID); err != nil {
			t.Fatalf("insert failing outbox event: %v", err)
		}
		t.Cleanup(func() {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cleanCancel()
			_, _ = pool.Exec(cleanCtx, `DELETE FROM outbox_events WHERE id = $1`, eventID)
		})

		failHandler := &failingHandler{}
		relay := NewOutboxRelay(pool, failHandler, 2)
		relay.pollInterval = 40 * time.Millisecond

		relayCtx, relayCancel := context.WithCancel(ctx)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			relay.Start(relayCtx)
		}()

		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var status string
			if err := pool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE id = $1`, eventID).Scan(&status); err != nil {
				t.Fatalf("query status: %v", err)
			}
			if status == domain.OutboxStatusDeadLetter {
				break
			}
			time.Sleep(40 * time.Millisecond)
		}

		relayCancel()
		wg.Wait()

		var status string
		var attempts int
		var publishedAt *time.Time
		if err := pool.QueryRow(
			ctx,
			`SELECT status, attempts, published_at FROM outbox_events WHERE id = $1`,
			eventID,
		).Scan(&status, &attempts, &publishedAt); err != nil {
			t.Fatalf("verify dead-letter event: %v", err)
		}
		if status != domain.OutboxStatusDeadLetter {
			t.Fatalf("expected status DEAD_LETTER, got %s", status)
		}
		if attempts != 5 {
			t.Fatalf("expected attempts == 5, got %d", attempts)
		}
		if publishedAt != nil {
			t.Fatalf("expected published_at to remain nil, got %v", publishedAt)
		}
	})
}

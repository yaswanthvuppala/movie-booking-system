package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"movie-booking-system/internal/domain"
)

const (
	defaultPollInterval = 500 * time.Millisecond
	defaultBatchSize    = 50
	defaultWorkerCount  = 4
	defaultMaxAttempts  = 5
)

// EventHandler processes a single outbox event. Implementations must be idempotent.
type EventHandler interface {
	Handle(ctx context.Context, event domain.OutboxEvent) error
}

type notificationPayload struct {
	BookingID   uuid.UUID `json:"booking_id"`
	PaymentID   uuid.UUID `json:"payment_id"`
	UserID      uuid.UUID `json:"user_id"`
	ShowID      uuid.UUID `json:"show_id"`
	GatewayRef  string    `json:"gateway_ref"`
	TotalAmount float64   `json:"total_amount"`
	Reason      string    `json:"reason"`
}

// NotificationHandler processes BookingConfirmed and RefundRequested outbox events idempotently.
type NotificationHandler struct {
	gateway   domain.PaymentGateway
	mu        sync.RWMutex
	processed map[uuid.UUID]struct{}
}

func NewNotificationHandler() *NotificationHandler {
	return NewNotificationHandlerWithGateway(nil)
}

func NewNotificationHandlerWithGateway(gateway domain.PaymentGateway) *NotificationHandler {
	return &NotificationHandler{
		gateway:   gateway,
		processed: make(map[uuid.UUID]struct{}),
	}
}

func (h *NotificationHandler) Handle(ctx context.Context, event domain.OutboxEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	h.mu.RLock()
	_, alreadyDone := h.processed[event.ID]
	h.mu.RUnlock()
	if alreadyDone {
		return nil
	}

	var p notificationPayload
	if err := json.Unmarshal(event.Payload, &p); err != nil {
		return fmt.Errorf("invalid payload for %s event %s: %w", event.EventType, event.ID, err)
	}

	switch event.EventType {
	case domain.OutboxEventBookingConfirmed:
		if p.BookingID == uuid.Nil {
			return fmt.Errorf("BookingConfirmed event %s missing booking_id", event.ID)
		}
		ticketCode := "ETKT-" + strings.ToUpper(p.BookingID.String()[:8])

		h.mu.Lock()
		if _, exists := h.processed[event.ID]; exists {
			h.mu.Unlock()
			return nil
		}
		h.processed[event.ID] = struct{}{}
		h.mu.Unlock()

		log.Printf("outbox notification: generated e-ticket %s for booking=%s user=%s show=%s",
			ticketCode, p.BookingID, p.UserID, p.ShowID)
		return nil

	case domain.OutboxEventRefundRequested:
		if p.BookingID == uuid.Nil && p.PaymentID == uuid.Nil {
			return fmt.Errorf("RefundRequested event %s missing booking_id and payment_id", event.ID)
		}

		var refundRef string
		if h.gateway != nil && strings.TrimSpace(p.GatewayRef) != "" {
			refundCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			resp, err := h.gateway.Refund(refundCtx, domain.RefundRequest{
				PaymentID:  p.PaymentID,
				BookingID:  p.BookingID,
				GatewayRef: p.GatewayRef,
				Amount:     p.TotalAmount,
				Reason:     p.Reason,
			})
			cancel()
			if err != nil {
				return fmt.Errorf("gateway refund for payment %s (booking %s): %w", p.PaymentID, p.BookingID, err)
			}
			if resp != nil {
				refundRef = resp.RefundRef
			}
		}

		h.mu.Lock()
		if _, exists := h.processed[event.ID]; exists {
			h.mu.Unlock()
			return nil
		}
		h.processed[event.ID] = struct{}{}
		h.mu.Unlock()

		log.Printf("outbox notification: refund requested for payment=%s booking=%s amount=%.2f gateway_ref=%s refund_ref=%s reason=%q",
			p.PaymentID, p.BookingID, p.TotalAmount, p.GatewayRef, refundRef, p.Reason)
		return nil

	default:
		return fmt.Errorf("unsupported outbox event type %q (event %s)", event.EventType, event.ID)
	}
}

func (h *NotificationHandler) HasProcessed(eventID uuid.UUID) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.processed[eventID]
	return ok
}

type outboxJob struct {
	event   domain.OutboxEvent
	batchWg *sync.WaitGroup
}

// OutboxRelay polls outbox_events and fans out work across a fixed pool of worker goroutines.
type OutboxRelay struct {
	pool         *pgxpool.Pool
	handler      EventHandler
	pollInterval time.Duration
	batchSize    int
	workerCount  int
	maxAttempts  int
}

func NewOutboxRelay(pool *pgxpool.Pool, handler EventHandler, workerCount int) *OutboxRelay {
	if workerCount <= 0 {
		workerCount = defaultWorkerCount
	}
	return &OutboxRelay{
		pool:         pool,
		handler:      handler,
		pollInterval: defaultPollInterval,
		batchSize:    defaultBatchSize,
		workerCount:  workerCount,
		maxAttempts:  defaultMaxAttempts,
	}
}

// Start launches the fixed worker pool and polls outbox_events every 500ms until ctx is cancelled.
// It waits for all active workers to finish before returning.
func (r *OutboxRelay) Start(ctx context.Context) {
	if r.pool == nil || r.handler == nil {
		log.Printf("warning: outbox relay not started (pool or handler is nil)")
		return
	}

	jobs := make(chan outboxJob, r.batchSize)
	var workersWg sync.WaitGroup

	workersWg.Add(r.workerCount)
	for i := 0; i < r.workerCount; i++ {
		go func(workerID int) {
			defer workersWg.Done()
			for job := range jobs {
				r.processEvent(ctx, workerID, job.event)
				job.batchWg.Done()
			}
		}(i + 1)
	}

	log.Printf("outbox relay started (workers=%d, poll=%s, batch=%d)", r.workerCount, r.pollInterval, r.batchSize)

	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			close(jobs)
			workersWg.Wait()
			log.Println("outbox relay stopped cleanly")
			return
		case <-ticker.C:
			r.pollAndDispatch(ctx, jobs)
		}
	}
}

func (r *OutboxRelay) pollAndDispatch(ctx context.Context, jobs chan<- outboxJob) {
	events, err := r.fetchPendingBatch(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("warning: outbox poll failed: %v", err)
		}
		return
	}
	if len(events) == 0 {
		return
	}

	var batchWg sync.WaitGroup
	for _, ev := range events {
		batchWg.Add(1)
		select {
		case jobs <- outboxJob{event: ev, batchWg: &batchWg}:
		case <-ctx.Done():
			batchWg.Done()
			batchWg.Wait()
			return
		}
	}

	// Wait for the current batch to finish updating outbox_events before the next poll tick.
	batchWg.Wait()
}

func (r *OutboxRelay) fetchPendingBatch(ctx context.Context) ([]domain.OutboxEvent, error) {
	pollCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(pollCtx)
	if err != nil {
		return nil, fmt.Errorf("begin outbox poll tx: %w", err)
	}
	defer tx.Rollback(pollCtx)

	const query = `
		SELECT id, event_type, payload, attempts
		FROM outbox_events
		WHERE status = 'PENDING'
		ORDER BY created_at
		LIMIT $1
		FOR UPDATE SKIP LOCKED`

	rows, err := tx.Query(pollCtx, query, r.batchSize)
	if err != nil {
		return nil, fmt.Errorf("query pending outbox events: %w", err)
	}

	events := make([]domain.OutboxEvent, 0)
	for rows.Next() {
		var ev domain.OutboxEvent
		if err := rows.Scan(&ev.ID, &ev.EventType, &ev.Payload, &ev.Attempts); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan outbox event: %w", err)
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate outbox events: %w", err)
	}
	rows.Close()

	if err := tx.Commit(pollCtx); err != nil {
		return nil, fmt.Errorf("commit outbox poll tx: %w", err)
	}

	return events, nil
}

func (r *OutboxRelay) processEvent(ctx context.Context, workerID int, ev domain.OutboxEvent) {
	err := r.handler.Handle(ctx, ev)

	// Detach DB status persistence from immediate signal cancellation so completed work is recorded.
	dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err == nil {
		const publishQuery = `
			UPDATE outbox_events
			SET status = $2,
			    published_at = now()
			WHERE id = $1
			  AND status = 'PENDING'`
		if _, dbErr := r.pool.Exec(dbCtx, publishQuery, ev.ID, domain.OutboxStatusPublished); dbErr != nil {
			log.Printf("warning: worker %d failed to mark outbox event %s PUBLISHED: %v", workerID, ev.ID, dbErr)
		}
		return
	}

	log.Printf("warning: worker %d failed processing outbox event %s (%s, attempt %d/%d): %v",
		workerID, ev.ID, ev.EventType, ev.Attempts+1, r.maxAttempts, err)

	const failQuery = `
		UPDATE outbox_events
		SET attempts = attempts + 1,
		    status = CASE
		        WHEN attempts + 1 >= $2 THEN $3
		        ELSE status
		    END
		WHERE id = $1
		  AND status = 'PENDING'`

	if _, dbErr := r.pool.Exec(dbCtx, failQuery, ev.ID, r.maxAttempts, domain.OutboxStatusDeadLetter); dbErr != nil {
		log.Printf("warning: worker %d failed to update attempts for outbox event %s: %v", workerID, ev.ID, dbErr)
	}
}

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	seatEventPublishTimeout  = 2 * time.Second
	seatEventPublishAttempts = 2
	seatEventPublishBackoff  = 100 * time.Millisecond
)

// SeatUpdateEvent is published to Redis Pub/Sub channel seat-updates:<showID>
// whenever a booking mutation, webhook, or hold expiry changes seat state.
type SeatUpdateEvent struct {
	ShowID    uuid.UUID   `json:"show_id"`
	SeatIDs   []uuid.UUID `json:"seat_ids"`
	Status    string      `json:"status"`
	HeldUntil *time.Time  `json:"held_until,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

// SeatUpdatesChannel returns the Redis Pub/Sub channel name for a show's live seat updates.
func SeatUpdatesChannel(showID uuid.UUID) string {
	return fmt.Sprintf("seat-updates:%s", showID.String())
}

// SeatEventPublisher broadcasts seat status mutations to real-time subscribers.
type SeatEventPublisher interface {
	PublishSeatUpdate(ctx context.Context, showID uuid.UUID, seatIDs []uuid.UUID, status string, heldUntil *time.Time)
}

// RedisSeatEventPublisher publishes SeatUpdateEvent JSON messages to Redis Pub/Sub
// with a bounded retry on a detached timeout context so client disconnects never
// cancel the broadcast.
type RedisSeatEventPublisher struct {
	rdb         *redis.Client
	timeout     time.Duration
	maxAttempts int
	backoff     time.Duration
}

// NewRedisSeatEventPublisher creates a resilient Redis-backed SeatEventPublisher.
func NewRedisSeatEventPublisher(rdb *redis.Client) *RedisSeatEventPublisher {
	return &RedisSeatEventPublisher{
		rdb:         rdb,
		timeout:     seatEventPublishTimeout,
		maxAttempts: seatEventPublishAttempts,
		backoff:     seatEventPublishBackoff,
	}
}

// PublishSeatUpdate marshals and publishes a SeatUpdateEvent to seat-updates:<showID>.
// Publish errors are retried briefly and logged without failing committed mutations.
func (p *RedisSeatEventPublisher) PublishSeatUpdate(
	_ context.Context,
	showID uuid.UUID,
	seatIDs []uuid.UUID,
	status string,
	heldUntil *time.Time,
) {
	if p == nil || p.rdb == nil || showID == uuid.Nil || len(seatIDs) == 0 {
		return
	}

	event := SeatUpdateEvent{
		ShowID:    showID,
		SeatIDs:   seatIDs,
		Status:    status,
		HeldUntil: heldUntil,
		Timestamp: time.Now().UTC(),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		slog.Warn("failed to marshal seat update event",
			"show_id", showID,
			"status", status,
			"seat_ids", seatIDs,
			"err", err,
		)
		return
	}

	timeout := p.timeout
	if timeout <= 0 {
		timeout = seatEventPublishTimeout
	}
	maxAttempts := p.maxAttempts
	if maxAttempts <= 0 {
		maxAttempts = seatEventPublishAttempts
	}
	backoff := p.backoff
	if backoff < 0 {
		backoff = 0
	}

	pubCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	channel := SeatUpdatesChannel(showID)
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		lastErr = p.rdb.Publish(pubCtx, channel, payload).Err()
		if lastErr == nil {
			slog.Debug("seat update published",
				"channel", channel,
				"show_id", showID,
				"status", status,
				"seats", len(seatIDs),
				"attempt", attempt,
			)
			return
		}

		if attempt < maxAttempts && backoff > 0 {
			timer := time.NewTimer(backoff)
			select {
			case <-timer.C:
			case <-pubCtx.Done():
				timer.Stop()
				attempt = maxAttempts
			}
		}
	}

	slog.Warn("redis PUBLISH failed for seat updates after retries",
		"channel", channel,
		"show_id", showID,
		"status", status,
		"seat_ids", seatIDs,
		"attempts", maxAttempts,
		"err", lastErr,
	)
}

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/service"
)

const (
	defaultSSEHeartbeatInterval = 25 * time.Second
	sseSubscribeAckTimeout      = 5 * time.Second
	sseUnsubscribeTimeout       = time.Second
)

// ShowHandler serves Server-Sent Events streams for live show seat-map updates.
type ShowHandler struct {
	rdb               *redis.Client
	heartbeatInterval time.Duration
}

// NewShowHandler constructs a ShowHandler backed by Redis Pub/Sub.
func NewShowHandler(rdb *redis.Client) *ShowHandler {
	return &ShowHandler{
		rdb:               rdb,
		heartbeatInterval: defaultSSEHeartbeatInterval,
	}
}

// StreamShowSeats streams real-time seat status updates for a show via SSE.
func (h *ShowHandler) StreamShowSeats(w http.ResponseWriter, r *http.Request) {
	showID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid show id")
		return
	}

	if h.rdb == nil {
		writeError(w, http.StatusServiceUnavailable, "live seat updates unavailable")
		return
	}

	channel := service.SeatUpdatesChannel(showID)
	pubsub := h.rdb.Subscribe(r.Context(), channel)
	defer func() {
		unsubCtx, cancel := context.WithTimeout(context.Background(), sseUnsubscribeTimeout)
		defer cancel()
		_ = pubsub.Unsubscribe(unsubCtx, channel)
		_ = pubsub.Close()
	}()

	// Wait for Redis to acknowledge the subscription before calling Channel() or
	// sending the connected event so publishers immediately see the subscriber.
	subCtx, subCancel := context.WithTimeout(r.Context(), sseSubscribeAckTimeout)
	_, err = pubsub.Receive(subCtx)
	subCancel()
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		slog.Warn("redis SUBSCRIBE failed for seat updates", "channel", channel, "error", err)
		writeError(w, http.StatusServiceUnavailable, "live seat updates unavailable")
		return
	}

	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("failed to clear SSE write deadline", "show_id", showID, "error", err)
	}

	flusher, hasFlusher := w.(http.Flusher)
	flush := func() error {
		if err := rc.Flush(); err != nil {
			if hasFlusher && errors.Is(err, http.ErrNotSupported) {
				flusher.Flush()
				return nil
			}
			return err
		}
		return nil
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if _, err := fmt.Fprintf(w, "event: connected\ndata: {\"show_id\":%q}\n\n", showID.String()); err != nil {
		return
	}
	if err := flush(); err != nil {
		return
	}

	heartbeatInterval := h.heartbeatInterval
	if heartbeatInterval <= 0 {
		heartbeatInterval = defaultSSEHeartbeatInterval
	}
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	msgCh := pubsub.Channel()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-msgCh:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "event: seat_update\ndata: %s\n\n", msg.Payload); err != nil {
				return
			}
			if err := flush(); err != nil {
				return
			}
		case <-ticker.C:
			if _, err := w.Write([]byte(": heartbeat\n\n")); err != nil {
				return
			}
			if err := flush(); err != nil {
				return
			}
		}
	}
}

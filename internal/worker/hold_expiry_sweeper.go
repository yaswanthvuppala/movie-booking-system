package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// SeatEventPublisher broadcasts seat status mutations to real-time subscribers.
// Satisfied structurally by service.SeatEventPublisher implementations.
type SeatEventPublisher interface {
	PublishSeatUpdate(ctx context.Context, showID uuid.UUID, seatIDs []uuid.UUID, status string, heldUntil *time.Time)
}

const (
	defaultHoldSweepInterval = 5 * time.Second
	holdSweepQueryTimeout    = 3 * time.Second
	holdSweepCacheTimeout    = 2 * time.Second
)

// HoldExpirySweeper periodically releases expired seat holds in PostgreSQL,
// invalidates affected seatmap caches, and broadcasts "available" SSE updates
// from the authoritative server clock.
type HoldExpirySweeper struct {
	pool      *pgxpool.Pool
	rdb       *redis.Client
	publisher SeatEventPublisher
	interval  time.Duration
}

// NewHoldExpirySweeper constructs a HoldExpirySweeper.
func NewHoldExpirySweeper(
	pool *pgxpool.Pool,
	rdb *redis.Client,
	publisher SeatEventPublisher,
	interval time.Duration,
) *HoldExpirySweeper {
	if interval <= 0 {
		interval = defaultHoldSweepInterval
	}
	return &HoldExpirySweeper{
		pool:      pool,
		rdb:       rdb,
		publisher: publisher,
		interval:  interval,
	}
}

// Start sweeps expired holds on each tick until ctx is cancelled.
func (s *HoldExpirySweeper) Start(ctx context.Context) {
	if s == nil || s.pool == nil {
		slog.Warn("hold expiry sweeper not started (pool is nil)")
		return
	}

	interval := s.interval
	if interval <= 0 {
		interval = defaultHoldSweepInterval
	}

	slog.Info("hold expiry sweeper started", "interval", interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("hold expiry sweeper stopped cleanly")
			return
		case <-ticker.C:
			if released, err := s.SweepExpiredHolds(ctx); err != nil {
				if !errors.Is(err, context.Canceled) {
					slog.Warn("hold expiry sweep failed", "err", err)
				}
			} else if released > 0 {
				slog.Info("expired seat holds released", "seats", released)
			}
		}
	}
}

// SweepExpiredHolds atomically flips expired held rows back to available,
// invalidates seatmap:<showID>, and publishes "available" seat updates.
func (s *HoldExpirySweeper) SweepExpiredHolds(ctx context.Context) (int, error) {
	if s == nil || s.pool == nil {
		return 0, nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, holdSweepQueryTimeout)
	defer cancel()

	const releaseExpiredQuery = `
		UPDATE show_seats
		SET status = 'available', held_by = NULL, held_until = NULL
		WHERE status = 'held' AND held_until <= now()
		RETURNING show_id, seat_id`

	rows, err := s.pool.Query(queryCtx, releaseExpiredQuery)
	if err != nil {
		return 0, fmt.Errorf("release expired show_seats: %w", err)
	}
	defer rows.Close()

	byShow := make(map[uuid.UUID][]uuid.UUID)
	total := 0
	for rows.Next() {
		var showID, seatID uuid.UUID
		if err := rows.Scan(&showID, &seatID); err != nil {
			return 0, fmt.Errorf("scan expired show_seat: %w", err)
		}
		byShow[showID] = append(byShow[showID], seatID)
		total++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate expired show_seats: %w", err)
	}

	for showID, seatIDs := range byShow {
		if s.rdb != nil {
			cacheKey := fmt.Sprintf("seatmap:%s", showID.String())
			delCtx, delCancel := context.WithTimeout(context.Background(), holdSweepCacheTimeout)
			if err := s.rdb.Del(delCtx, cacheKey).Err(); err != nil {
				slog.Warn("redis DEL failed for expired seatmap", "key", cacheKey, "show_id", showID, "err", err)
			}
			delCancel()
		}

		if s.publisher != nil {
			s.publisher.PublishSeatUpdate(ctx, showID, seatIDs, "available", nil)
		}
	}

	return total, nil
}

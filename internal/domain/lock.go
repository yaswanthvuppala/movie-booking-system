package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SeatLockProvider manages short-lived distributed seat locks for a show.
type SeatLockProvider interface {
	LockAll(ctx context.Context, showID uuid.UUID, seatIDs []uuid.UUID, userID uuid.UUID, ttl time.Duration) (bool, error)
	HoldsAll(ctx context.Context, showID uuid.UUID, seatIDs []uuid.UUID, userID uuid.UUID) (bool, error)
	UnlockAll(ctx context.Context, showID uuid.UUID, seatIDs []uuid.UUID, userID uuid.UUID) error
}

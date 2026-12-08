package repository

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"movie-booking-system/internal/domain"
)

type BookingRepo struct {
	pool *pgxpool.Pool
}

func NewBookingRepo(pool *pgxpool.Pool) *BookingRepo {
	return &BookingRepo{pool: pool}
}

func (r *BookingRepo) HoldSeats(ctx context.Context, userID, showID uuid.UUID, seatIDs []uuid.UUID) (*domain.Booking, error) {
	uniqueIDs, seatStrings := deduplicateSeatIDs(seatIDs)
	if len(uniqueIDs) == 0 {
		return nil, domain.ErrEmptySeatSelection
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin hold seats tx: %w", err)
	}
	defer tx.Rollback(ctx)

	const holdSeatsQuery = `
		UPDATE show_seats
		SET status = 'held',
		    held_by = $1,
		    held_until = now() + interval '5 minutes'
		WHERE show_id = $2
		  AND seat_id = ANY($3::uuid[])
		  AND (
		      status = 'available'
		      OR (status = 'held' AND held_until < now())
		  )
		RETURNING seat_id, price::float8, held_until`

	rows, err := tx.Query(ctx, holdSeatsQuery, userID, showID, seatStrings)
	if err != nil {
		return nil, fmt.Errorf("hold show seats: %w", mapPgError(err))
	}

	heldSeatIDs := make([]uuid.UUID, 0, len(uniqueIDs))
	var totalAmount float64
	var expiresAt time.Time

	for rows.Next() {
		var seatID uuid.UUID
		var price float64
		var heldUntil time.Time

		if err := rows.Scan(&seatID, &price, &heldUntil); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan held seat: %w", err)
		}

		heldSeatIDs = append(heldSeatIDs, seatID)
		totalAmount += price
		expiresAt = heldUntil
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate held seats: %w", err)
	}
	rows.Close()

	if len(heldSeatIDs) != len(uniqueIDs) {
		return nil, domain.ErrSeatsUnavailable
	}

	totalAmount = math.Round(totalAmount*100) / 100

	const insertBookingQuery = `
		INSERT INTO bookings (user_id, show_id, status, total_amount)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`

	booking := &domain.Booking{
		UserID:      userID,
		ShowID:      showID,
		SeatIDs:     heldSeatIDs,
		Status:      domain.BookingStatusPending,
		TotalAmount: totalAmount,
		ExpiresAt:   expiresAt,
	}

	err = tx.QueryRow(
		ctx,
		insertBookingQuery,
		userID,
		showID,
		domain.BookingStatusPending,
		totalAmount,
	).Scan(&booking.ID, &booking.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create booking: %w", mapPgError(err))
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit hold seats tx: %w", err)
	}

	return booking, nil
}

func deduplicateSeatIDs(seatIDs []uuid.UUID) ([]uuid.UUID, []string) {
	seen := make(map[uuid.UUID]struct{}, len(seatIDs))
	unique := make([]uuid.UUID, 0, len(seatIDs))
	asStrings := make([]string, 0, len(seatIDs))

	for _, id := range seatIDs {
		if id == uuid.Nil {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
		asStrings = append(asStrings, id.String())
	}

	return unique, asStrings
}

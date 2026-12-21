package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"movie-booking-system/internal/domain"
)

type PaymentRepo struct {
	pool *pgxpool.Pool
}

func NewPaymentRepo(pool *pgxpool.Pool) *PaymentRepo {
	return &PaymentRepo{pool: pool}
}

func (r *PaymentRepo) CreateOrGetIdempotentPayment(
	ctx context.Context,
	userID, bookingID uuid.UUID,
	idempotencyKey string,
) (*domain.Payment, bool, error) {
	// Fast path: if this idempotency key was already recorded, validate ownership and return it.
	const existingQuery = `
		SELECT p.id, p.booking_id, p.idempotency_key, p.amount::float8, p.status, COALESCE(p.gateway_ref, ''), p.created_at,
		       b.user_id
		FROM payments p
		JOIN bookings b ON b.id = p.booking_id
		WHERE p.idempotency_key = $1`

	var existing domain.Payment
	var ownerID uuid.UUID
	err := r.pool.QueryRow(ctx, existingQuery, idempotencyKey).Scan(
		&existing.ID,
		&existing.BookingID,
		&existing.IdempotencyKey,
		&existing.Amount,
		&existing.Status,
		&existing.GatewayRef,
		&existing.CreatedAt,
		&ownerID,
	)
	if err == nil {
		if ownerID != userID {
			return nil, false, domain.ErrBookingForbidden
		}
		if existing.BookingID != bookingID {
			return nil, false, domain.ErrIdempotencyKeyConflict
		}
		return &existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, fmt.Errorf("lookup existing payment: %w", err)
	}

	// Verify booking ownership, status, and amount before creating a new payment.
	var bookingOwner uuid.UUID
	var bookingStatus string
	var totalAmount float64
	err = r.pool.QueryRow(
		ctx,
		`SELECT user_id, status, total_amount::float8 FROM bookings WHERE id = $1`,
		bookingID,
	).Scan(&bookingOwner, &bookingStatus, &totalAmount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, domain.ErrBookingNotFound
		}
		return nil, false, fmt.Errorf("load booking for payment: %w", err)
	}
	if bookingOwner != userID {
		return nil, false, domain.ErrBookingForbidden
	}
	if bookingStatus != domain.BookingStatusPending {
		return nil, false, domain.ErrBookingInvalidState
	}

	// Atomically insert or return the existing row if a concurrent request won the race.
	const upsertQuery = `
		WITH inserted AS (
			INSERT INTO payments (booking_id, idempotency_key, amount, status)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (idempotency_key) DO NOTHING
			RETURNING id, booking_id, idempotency_key, amount::float8 AS amount, status, COALESCE(gateway_ref, '') AS gateway_ref, created_at
		)
		SELECT id, booking_id, idempotency_key, amount, status, gateway_ref, created_at, TRUE AS created
		FROM inserted
		UNION ALL
		SELECT id, booking_id, idempotency_key, amount::float8 AS amount, status, COALESCE(gateway_ref, '') AS gateway_ref, created_at, FALSE AS created
		FROM payments
		WHERE idempotency_key = $2
		LIMIT 1`

	var payment domain.Payment
	var created bool
	err = r.pool.QueryRow(
		ctx,
		upsertQuery,
		bookingID,
		idempotencyKey,
		totalAmount,
		domain.PaymentStatusInitiated,
	).Scan(
		&payment.ID,
		&payment.BookingID,
		&payment.IdempotencyKey,
		&payment.Amount,
		&payment.Status,
		&payment.GatewayRef,
		&payment.CreatedAt,
		&created,
	)
	if err != nil {
		return nil, false, fmt.Errorf("create idempotent payment: %w", mapPgError(err))
	}
	if payment.BookingID != bookingID {
		return nil, false, domain.ErrIdempotencyKeyConflict
	}

	return &payment, created, nil
}

func (r *PaymentRepo) UpdateGatewayRef(ctx context.Context, paymentID uuid.UUID, gatewayRef string) (*domain.Payment, error) {
	const query = `
		UPDATE payments
		SET gateway_ref = $2
		WHERE id = $1
		RETURNING id, booking_id, idempotency_key, amount::float8, status, COALESCE(gateway_ref, ''), created_at`

	var p domain.Payment
	err := r.pool.QueryRow(ctx, query, paymentID, gatewayRef).Scan(
		&p.ID,
		&p.BookingID,
		&p.IdempotencyKey,
		&p.Amount,
		&p.Status,
		&p.GatewayRef,
		&p.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPaymentNotFound
		}
		return nil, fmt.Errorf("update payment gateway_ref: %w", err)
	}
	return &p, nil
}

func (r *PaymentRepo) MarkPaymentFailed(ctx context.Context, paymentID uuid.UUID) (*domain.Payment, error) {
	const query = `
		UPDATE payments
		SET status = $2
		WHERE id = $1
		RETURNING id, booking_id, idempotency_key, amount::float8, status, COALESCE(gateway_ref, ''), created_at`

	var p domain.Payment
	err := r.pool.QueryRow(ctx, query, paymentID, domain.PaymentStatusFailed).Scan(
		&p.ID,
		&p.BookingID,
		&p.IdempotencyKey,
		&p.Amount,
		&p.Status,
		&p.GatewayRef,
		&p.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPaymentNotFound
		}
		return nil, fmt.Errorf("mark payment failed: %w", err)
	}
	return &p, nil
}

func (r *PaymentRepo) ProcessPaymentWebhook(ctx context.Context, payload domain.PaymentWebhookPayload) (*domain.WebhookResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin payment webhook tx: %w", err)
	}
	defer tx.Rollback(ctx)

	payment, err := lockPaymentForWebhook(ctx, tx, payload)
	if err != nil {
		return nil, err
	}

	if payload.GatewayRef != "" && payment.GatewayRef == "" {
		if _, err := tx.Exec(ctx, `UPDATE payments SET gateway_ref = $2 WHERE id = $1`, payment.ID, payload.GatewayRef); err != nil {
			return nil, fmt.Errorf("update payment gateway_ref on webhook: %w", err)
		}
		payment.GatewayRef = payload.GatewayRef
	}

	// Lock the booking row to serialize confirmation/expiration transitions.
	var bookingUserID, showID uuid.UUID
	var bookingStatus string
	var seatCount int
	var totalAmount float64
	err = tx.QueryRow(
		ctx,
		`SELECT user_id, show_id, status, seat_count, total_amount::float8
		 FROM bookings
		 WHERE id = $1
		 FOR UPDATE`,
		payment.BookingID,
	).Scan(&bookingUserID, &showID, &bookingStatus, &seatCount, &totalAmount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingNotFound
		}
		return nil, fmt.Errorf("lock booking for webhook: %w", err)
	}

	seatIDs, seatStrings, err := getBookingSeats(ctx, tx, payment.BookingID)
	if err != nil {
		return nil, err
	}

	// Duplicate webhook check: if payment already reached a terminal state, return idempotently.
	if payment.Status == domain.PaymentStatusSucceeded ||
		payment.Status == domain.PaymentStatusRefunded ||
		(payment.Status == domain.PaymentStatusFailed && payload.Status == domain.PaymentStatusFailed) {
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit duplicate webhook tx: %w", err)
		}
		return &domain.WebhookResult{
			Payment:          payment,
			BookingStatus:    bookingStatus,
			ShowID:           showID,
			UserID:           bookingUserID,
			SeatIDs:          seatIDs,
			AlreadyProcessed: true,
		}, nil
	}

	if payload.Status == domain.PaymentStatusFailed {
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2 WHERE id = $1`, payment.ID, domain.PaymentStatusFailed); err != nil {
			return nil, fmt.Errorf("mark payment failed: %w", err)
		}
		payment.Status = domain.PaymentStatusFailed

		var releasedSeatIDs []uuid.UUID
		if bookingStatus == domain.BookingStatusPending {
			if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $2 WHERE id = $1`, payment.BookingID, domain.BookingStatusFailed); err != nil {
				return nil, fmt.Errorf("mark booking failed: %w", err)
			}
			bookingStatus = domain.BookingStatusFailed

			var releaseErr error
			releasedSeatIDs, releaseErr = releaseHeldSeats(ctx, tx, showID, bookingUserID, seatStrings)
			if releaseErr != nil {
				return nil, fmt.Errorf("release seats on failed payment: %w", releaseErr)
			}
		}

		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit failed payment webhook tx: %w", err)
		}
		return &domain.WebhookResult{
			Payment:         payment,
			BookingStatus:   bookingStatus,
			ShowID:          showID,
			UserID:          bookingUserID,
			SeatIDs:         seatIDs,
			ReleasedSeatIDs: releasedSeatIDs,
		}, nil
	}

	// Webhook reports SUCCEEDED: check if booking is already non-pending or seats still valid.
	if bookingStatus != domain.BookingStatusPending {
		if bookingStatus == domain.BookingStatusConfirmed {
			if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2 WHERE id = $1`, payment.ID, domain.PaymentStatusSucceeded); err != nil {
				return nil, fmt.Errorf("mark payment succeeded: %w", err)
			}
			payment.Status = domain.PaymentStatusSucceeded
			if err := tx.Commit(ctx); err != nil {
				return nil, fmt.Errorf("commit already-confirmed webhook tx: %w", err)
			}
			return &domain.WebhookResult{
				Payment:          payment,
				BookingStatus:    bookingStatus,
				ShowID:           showID,
				UserID:           bookingUserID,
				SeatIDs:          seatIDs,
				AlreadyProcessed: true,
			}, nil
		}

		// Hold expired / cancelled before webhook arrived -> mark FAILED + REFUNDED.
		return finalizeRefundTx(ctx, tx, payment, bookingUserID, showID, seatIDs, seatStrings, payload.AlternateGatewayRef)
	}

	if _, err := tx.Exec(ctx, "SAVEPOINT before_webhook_seat_book"); err != nil {
		return nil, fmt.Errorf("create webhook savepoint: %w", err)
	}

	const bookSeatsQuery = `
		UPDATE show_seats
		SET status = 'booked',
		    held_by = NULL,
		    held_until = NULL
		WHERE show_id = $1
		  AND held_by = $2
		  AND status = 'held'
		  AND held_until > now()
		  AND seat_id = ANY($3::uuid[])
		RETURNING seat_id`

	rows, err := tx.Query(ctx, bookSeatsQuery, showID, bookingUserID, seatStrings)
	if err != nil {
		return nil, fmt.Errorf("book show seats in webhook: %w", mapPgError(err))
	}

	bookedCount := 0
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan booked seat: %w", err)
		}
		bookedCount++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate booked seats: %w", err)
	}
	rows.Close()

	if bookedCount < seatCount {
		if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT before_webhook_seat_book"); err != nil {
			return nil, fmt.Errorf("rollback webhook savepoint: %w", err)
		}
		return finalizeRefundTx(ctx, tx, payment, bookingUserID, showID, seatIDs, seatStrings, payload.AlternateGatewayRef)
	}

	if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT before_webhook_seat_book"); err != nil {
		return nil, fmt.Errorf("release webhook savepoint: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $2 WHERE id = $1`, payment.BookingID, domain.BookingStatusConfirmed); err != nil {
		return nil, fmt.Errorf("confirm booking in webhook: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2 WHERE id = $1`, payment.ID, domain.PaymentStatusSucceeded); err != nil {
		return nil, fmt.Errorf("mark payment succeeded: %w", err)
	}
	payment.Status = domain.PaymentStatusSucceeded

	eventPayload, err := json.Marshal(map[string]any{
		"booking_id":   payment.BookingID,
		"payment_id":   payment.ID,
		"user_id":      bookingUserID,
		"show_id":      showID,
		"seat_ids":     seatIDs,
		"total_amount": totalAmount,
		"confirmed_at": time.Now().UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("marshal outbox payload: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO outbox_events (event_type, payload, status) VALUES ($1, $2::jsonb, $3)`,
		domain.OutboxEventBookingConfirmed,
		string(eventPayload),
		domain.OutboxStatusPending,
	); err != nil {
		return nil, fmt.Errorf("insert outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit webhook confirm tx: %w", err)
	}

	return &domain.WebhookResult{
		Payment:           payment,
		BookingStatus:     domain.BookingStatusConfirmed,
		ShowID:            showID,
		UserID:            bookingUserID,
		SeatIDs:           seatIDs,
		OutboxEventPlaced: true,
	}, nil
}

func finalizeRefundTx(
	ctx context.Context,
	tx pgx.Tx,
	payment *domain.Payment,
	userID, showID uuid.UUID,
	seatIDs []uuid.UUID,
	seatStrings []string,
	refundGatewayRef string,
) (*domain.WebhookResult, error) {
	releasedSeatIDs, err := releaseHeldSeats(ctx, tx, showID, userID, seatStrings)
	if err != nil {
		return nil, fmt.Errorf("release expired user holds: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $2 WHERE id = $1`, payment.BookingID, domain.BookingStatusFailed); err != nil {
		return nil, fmt.Errorf("mark booking failed on expired hold: %w", err)
	}

	refundRef := strings.TrimSpace(refundGatewayRef)
	if refundRef != "" && refundRef != payment.GatewayRef {
		if _, err := tx.Exec(
			ctx,
			`UPDATE payments SET status = $2, gateway_ref = $3 WHERE id = $1`,
			payment.ID, domain.PaymentStatusRefunded, refundRef,
		); err != nil {
			return nil, fmt.Errorf("mark payment refunded and store gateway_ref: %w", err)
		}
		payment.GatewayRef = refundRef
	} else {
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2 WHERE id = $1`, payment.ID, domain.PaymentStatusRefunded); err != nil {
			return nil, fmt.Errorf("mark payment refunded on expired hold: %w", err)
		}
	}
	payment.Status = domain.PaymentStatusRefunded

	eventPayload, err := json.Marshal(map[string]any{
		"booking_id":   payment.BookingID,
		"payment_id":   payment.ID,
		"user_id":      userID,
		"show_id":      showID,
		"gateway_ref":  payment.GatewayRef,
		"total_amount": payment.Amount,
		"reason":       "seat_lock_expired_mid_payment",
	})
	if err != nil {
		return nil, fmt.Errorf("marshal refund outbox payload: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO outbox_events (event_type, payload, status) VALUES ($1, $2::jsonb, $3)`,
		domain.OutboxEventRefundRequested,
		string(eventPayload),
		domain.OutboxStatusPending,
	); err != nil {
		return nil, fmt.Errorf("insert refund outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit refund webhook tx: %w", err)
	}

	return &domain.WebhookResult{
		Payment:           payment,
		BookingStatus:     domain.BookingStatusFailed,
		ShowID:            showID,
		UserID:            userID,
		SeatIDs:           seatIDs,
		ReleasedSeatIDs:   releasedSeatIDs,
		RefundRequired:    true,
		OutboxEventPlaced: true,
	}, nil
}

func releaseHeldSeats(
	ctx context.Context,
	tx pgx.Tx,
	showID, userID uuid.UUID,
	seatStrings []string,
) ([]uuid.UUID, error) {
	if len(seatStrings) == 0 {
		return nil, nil
	}

	rows, err := tx.Query(
		ctx,
		`UPDATE show_seats
		 SET status = 'available', held_by = NULL, held_until = NULL
		 WHERE show_id = $1 AND held_by = $2 AND status = 'held' AND seat_id = ANY($3::uuid[])
		 RETURNING seat_id`,
		showID, userID, seatStrings,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	released := make([]uuid.UUID, 0, len(seatStrings))
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		released = append(released, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return released, nil
}

func lockPaymentForWebhook(ctx context.Context, tx pgx.Tx, payload domain.PaymentWebhookPayload) (*domain.Payment, error) {
	var whereClause string
	var args []any

	switch {
	case payload.PaymentID != uuid.Nil:
		whereClause = "id = $1"
		args = []any{payload.PaymentID}
	case strings.TrimSpace(payload.IdempotencyKey) != "":
		whereClause = "idempotency_key = $1"
		args = []any{strings.TrimSpace(payload.IdempotencyKey)}
	case strings.TrimSpace(payload.GatewayRef) != "":
		primaryRef := strings.TrimSpace(payload.GatewayRef)
		altRef := strings.TrimSpace(payload.AlternateGatewayRef)
		if altRef != "" && altRef != primaryRef {
			whereClause = "gateway_ref IN ($1, $2)"
			args = []any{primaryRef, altRef}
		} else {
			whereClause = "gateway_ref = $1"
			args = []any{primaryRef}
		}
	default:
		return nil, domain.ErrPaymentNotFound
	}

	query := fmt.Sprintf(
		`SELECT id, booking_id, idempotency_key, amount::float8, status, COALESCE(gateway_ref, ''), created_at
		 FROM payments
		 WHERE %s
		 FOR UPDATE`,
		whereClause,
	)

	var p domain.Payment
	err := tx.QueryRow(ctx, query, args...).Scan(
		&p.ID,
		&p.BookingID,
		&p.IdempotencyKey,
		&p.Amount,
		&p.Status,
		&p.GatewayRef,
		&p.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPaymentNotFound
		}
		return nil, fmt.Errorf("lock payment for webhook: %w", err)
	}

	return &p, nil
}

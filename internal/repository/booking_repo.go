package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
		INSERT INTO bookings (user_id, show_id, status, total_amount, seat_count)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`

	booking := &domain.Booking{
		UserID:      userID,
		ShowID:      showID,
		SeatIDs:     heldSeatIDs,
		Status:      domain.BookingStatusPending,
		TotalAmount: totalAmount,
		ExpiresAt:   &expiresAt,
	}

	err = tx.QueryRow(
		ctx,
		insertBookingQuery,
		userID,
		showID,
		domain.BookingStatusPending,
		totalAmount,
		len(heldSeatIDs),
	).Scan(&booking.ID, &booking.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create booking: %w", mapPgError(err))
	}

	batch := &pgx.Batch{}
	for _, seatID := range heldSeatIDs {
		batch.Queue(`INSERT INTO booking_seats (booking_id, seat_id) VALUES ($1, $2)`, booking.ID, seatID)
	}
	br := tx.SendBatch(ctx, batch)
	for range heldSeatIDs {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return nil, fmt.Errorf("insert booking seat: %w", mapPgError(err))
		}
	}
	if err := br.Close(); err != nil {
		return nil, fmt.Errorf("close booking seats batch: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit hold seats tx: %w", err)
	}

	if err := r.hydrateBookingDetails(ctx, booking); err != nil {
		return nil, err
	}

	return booking, nil
}

func (r *BookingRepo) ConfirmBooking(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin confirm booking tx: %w", err)
	}
	defer tx.Rollback(ctx)

	const lockBookingQuery = `
		SELECT user_id, show_id, status, seat_count, total_amount::float8, created_at
		FROM bookings
		WHERE id = $1
		FOR UPDATE`

	var booking domain.Booking
	booking.ID = bookingID
	var seatCount int

	err = tx.QueryRow(ctx, lockBookingQuery, bookingID).Scan(
		&booking.UserID,
		&booking.ShowID,
		&booking.Status,
		&seatCount,
		&booking.TotalAmount,
		&booking.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingNotFound
		}
		return nil, fmt.Errorf("lock booking: %w", err)
	}

	if booking.UserID != userID {
		return nil, domain.ErrBookingForbidden
	}
	if booking.Status != domain.BookingStatusPending {
		return nil, domain.ErrBookingInvalidState
	}

	expectedSeatIDs, seatStrings, err := getBookingSeats(ctx, tx, bookingID)
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, "SAVEPOINT before_seat_update"); err != nil {
		return nil, fmt.Errorf("create savepoint: %w", err)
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

	rows, err := tx.Query(ctx, bookSeatsQuery, booking.ShowID, userID, seatStrings)
	if err != nil {
		return nil, fmt.Errorf("confirm show seats: %w", mapPgError(err))
	}

	bookedSeatIDs := make([]uuid.UUID, 0, seatCount)
	for rows.Next() {
		var seatID uuid.UUID
		if err := rows.Scan(&seatID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan booked seat: %w", err)
		}
		bookedSeatIDs = append(bookedSeatIDs, seatID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate booked seats: %w", err)
	}
	rows.Close()

	if len(bookedSeatIDs) < seatCount {
		if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT before_seat_update"); err != nil {
			return nil, fmt.Errorf("rollback savepoint: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $1 WHERE id = $2`, domain.BookingStatusExpired, bookingID); err != nil {
			return nil, fmt.Errorf("mark booking expired: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit expired booking: %w", err)
		}
		return nil, domain.ErrBookingExpired
	}

	if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT before_seat_update"); err != nil {
		return nil, fmt.Errorf("release savepoint: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $1 WHERE id = $2`, domain.BookingStatusConfirmed, bookingID); err != nil {
		return nil, fmt.Errorf("mark booking confirmed: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit confirm booking tx: %w", err)
	}

	booking.Status = domain.BookingStatusConfirmed
	booking.SeatIDs = expectedSeatIDs
	if err := r.hydrateBookingDetails(ctx, &booking); err != nil {
		return nil, err
	}
	return &booking, nil
}

func (r *BookingRepo) CancelBooking(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin cancel booking tx: %w", err)
	}
	defer tx.Rollback(ctx)

	const lockBookingQuery = `
		SELECT b.user_id, b.show_id, b.status, b.total_amount::float8, b.created_at,
		       (s.start_time <= now()) AS show_started,
		       (s.end_time <= now()) AS show_completed
		FROM bookings b
		JOIN shows s ON s.id = b.show_id
		WHERE b.id = $1
		FOR UPDATE OF b`

	var booking domain.Booking
	var showStarted, showCompleted bool
	booking.ID = bookingID

	err = tx.QueryRow(ctx, lockBookingQuery, bookingID).Scan(
		&booking.UserID,
		&booking.ShowID,
		&booking.Status,
		&booking.TotalAmount,
		&booking.CreatedAt,
		&showStarted,
		&showCompleted,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingNotFound
		}
		return nil, fmt.Errorf("lock booking for cancel: %w", err)
	}

	if booking.UserID != userID {
		return nil, domain.ErrBookingForbidden
	}
	if booking.Status != domain.BookingStatusPending && booking.Status != domain.BookingStatusConfirmed {
		return nil, domain.ErrBookingInvalidState
	}
	if showCompleted {
		return nil, domain.ErrBookingShowCompleted
	}
	if showStarted {
		return nil, domain.ErrBookingShowStarted
	}

	seatIDs, seatStrings, err := getBookingSeats(ctx, tx, bookingID)
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $1 WHERE id = $2`, domain.BookingStatusCancelled, bookingID); err != nil {
		return nil, fmt.Errorf("cancel booking: %w", err)
	}

	if len(seatStrings) > 0 {
		const releaseSeatsQuery = `
			UPDATE show_seats
			SET status = 'available',
			    held_by = NULL,
			    held_until = NULL
			WHERE show_id = $1
			  AND seat_id = ANY($2::uuid[])
			  AND (
			      (status = 'held' AND held_by = $3)
			      OR status = 'booked'
			  )`

		if _, err := tx.Exec(ctx, releaseSeatsQuery, booking.ShowID, seatStrings, userID); err != nil {
			return nil, fmt.Errorf("release show seats: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit cancel booking tx: %w", err)
	}

	booking.Status = domain.BookingStatusCancelled
	booking.SeatIDs = seatIDs
	if err := r.hydrateBookingDetails(ctx, &booking); err != nil {
		return nil, err
	}
	return &booking, nil
}

func (r *BookingRepo) GetBookingByID(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	const query = `
		SELECT id, user_id, show_id, status, total_amount::float8, created_at
		FROM bookings
		WHERE id = $1`

	var booking domain.Booking
	err := r.pool.QueryRow(ctx, query, bookingID).Scan(
		&booking.ID,
		&booking.UserID,
		&booking.ShowID,
		&booking.Status,
		&booking.TotalAmount,
		&booking.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingNotFound
		}
		return nil, fmt.Errorf("get booking by id: %w", err)
	}

	if booking.UserID != userID {
		return nil, domain.ErrBookingForbidden
	}

	seatIDs, seatStrings, err := getBookingSeats(ctx, r.pool, bookingID)
	if err != nil {
		return nil, err
	}
	booking.SeatIDs = seatIDs

	if booking.Status == domain.BookingStatusPending && len(seatStrings) > 0 {
		var expiresAt *time.Time
		const expiryQuery = `
			SELECT MAX(held_until)
			FROM show_seats
			WHERE show_id = $1
			  AND held_by = $2
			  AND status = 'held'
			  AND seat_id = ANY($3::uuid[])`
		if err := r.pool.QueryRow(ctx, expiryQuery, booking.ShowID, userID, seatStrings).Scan(&expiresAt); err == nil {
			booking.ExpiresAt = expiresAt
		}
	}

	if err := r.hydrateBookingDetails(ctx, &booking); err != nil {
		return nil, err
	}

	return &booking, nil
}

func (r *BookingRepo) ListBookingsByUser(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error) {
	const query = `
		SELECT id, user_id, show_id, status, total_amount::float8, created_at
		FROM bookings
		WHERE user_id = $1
		ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list bookings: %w", err)
	}

	bookings := make([]domain.Booking, 0)
	for rows.Next() {
		var b domain.Booking
		if err := rows.Scan(&b.ID, &b.UserID, &b.ShowID, &b.Status, &b.TotalAmount, &b.CreatedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan booking: %w", err)
		}
		bookings = append(bookings, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate bookings: %w", err)
	}
	rows.Close()

	for i := range bookings {
		seatIDs, _, err := getBookingSeats(ctx, r.pool, bookings[i].ID)
		if err != nil {
			return nil, err
		}
		bookings[i].SeatIDs = seatIDs
		if err := r.hydrateBookingDetails(ctx, &bookings[i]); err != nil {
			return nil, err
		}
	}

	return bookings, nil
}

func (r *BookingRepo) hydrateBookingDetails(ctx context.Context, booking *domain.Booking) error {
	const showQuery = `
		SELECT m.id, m.title, COALESCE(m.poster_url, ''), m.language, m.duration_minutes,
		       t.name, t.address, t.city, sc.screen_name,
		       s.start_time, s.end_time
		FROM shows s
		JOIN movies m ON m.id = s.movie_id
		JOIN screens sc ON sc.id = s.screen_id
		JOIN theatres t ON t.id = sc.theatre_id
		WHERE s.id = $1`

	var startTime, endTime time.Time
	err := r.pool.QueryRow(ctx, showQuery, booking.ShowID).Scan(
		&booking.MovieID,
		&booking.MovieTitle,
		&booking.MoviePosterURL,
		&booking.MovieLanguage,
		&booking.MovieDurationMinutes,
		&booking.TheatreName,
		&booking.TheatreAddress,
		&booking.City,
		&booking.ScreenName,
		&startTime,
		&endTime,
	)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("query booking show details: %w", err)
	}
	if err == nil {
		booking.ShowStartTime = &startTime
		booking.ShowEndTime = &endTime
	}

	const seatsQuery = `
		SELECT bs.seat_id, st.row_label, st.seat_number, st.seat_type, ss.price::float8
		FROM booking_seats bs
		JOIN seats st ON st.id = bs.seat_id
		JOIN show_seats ss ON ss.show_id = $1 AND ss.seat_id = bs.seat_id
		WHERE bs.booking_id = $2
		ORDER BY st.row_label ASC, st.seat_number ASC`

	rows, err := r.pool.Query(ctx, seatsQuery, booking.ShowID, booking.ID)
	if err != nil {
		return fmt.Errorf("query booking seat details: %w", err)
	}
	defer rows.Close()

	details := make([]domain.BookingSeatDetail, 0, len(booking.SeatIDs))
	for rows.Next() {
		var d domain.BookingSeatDetail
		if err := rows.Scan(&d.SeatID, &d.RowLabel, &d.SeatNumber, &d.SeatType, &d.Price); err != nil {
			return fmt.Errorf("scan booking seat detail: %w", err)
		}
		details = append(details, d)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate booking seat details: %w", err)
	}
	booking.Seats = details
	return nil
}

type seatQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func getBookingSeats(ctx context.Context, q seatQuerier, bookingID uuid.UUID) ([]uuid.UUID, []string, error) {
	rows, err := q.Query(ctx, `SELECT seat_id FROM booking_seats WHERE booking_id = $1`, bookingID)
	if err != nil {
		return nil, nil, fmt.Errorf("query booking seats: %w", err)
	}

	seatIDs := make([]uuid.UUID, 0)
	seatStrings := make([]string, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("scan booking seat: %w", err)
		}
		seatIDs = append(seatIDs, id)
		seatStrings = append(seatStrings, id.String())
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, fmt.Errorf("iterate booking seats: %w", err)
	}
	rows.Close()

	return seatIDs, seatStrings, nil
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

package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"movie-booking-system/internal/domain"
)

type MovieRepo struct {
	pool *pgxpool.Pool
}

func NewMovieRepo(pool *pgxpool.Pool) *MovieRepo {
	return &MovieRepo{pool: pool}
}

func (r *MovieRepo) CreateMovie(ctx context.Context, req domain.CreateMovieRequest) (*domain.Movie, error) {
	const query = `
		INSERT INTO movies (title, description, duration_minutes, language, release_date)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5::date)
		RETURNING id, title, COALESCE(description, ''), duration_minutes, language, release_date, created_at`

	var movie domain.Movie
	err := r.pool.QueryRow(
		ctx,
		query,
		req.Title,
		req.Description,
		req.DurationMinutes,
		req.Language,
		req.ReleaseDate,
	).Scan(
		&movie.ID,
		&movie.Title,
		&movie.Description,
		&movie.DurationMinutes,
		&movie.Language,
		&movie.ReleaseDate,
		&movie.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create movie: %w", mapPgError(err))
	}

	return &movie, nil
}

type TheatreRepo struct {
	pool *pgxpool.Pool
}

func NewTheatreRepo(pool *pgxpool.Pool) *TheatreRepo {
	return &TheatreRepo{pool: pool}
}

func (r *TheatreRepo) CreateTheatre(ctx context.Context, req domain.CreateTheatreRequest) (*domain.Theatre, error) {
	const query = `
		INSERT INTO theatres (name, address, city)
		VALUES ($1, $2, $3)
		RETURNING id, name, address, city, created_at`

	var theatre domain.Theatre
	err := r.pool.QueryRow(ctx, query, req.Name, req.Address, req.City).Scan(
		&theatre.ID,
		&theatre.Name,
		&theatre.Address,
		&theatre.City,
		&theatre.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create theatre: %w", mapPgError(err))
	}

	return &theatre, nil
}

type ScreenRepo struct {
	pool *pgxpool.Pool
}

func NewScreenRepo(pool *pgxpool.Pool) *ScreenRepo {
	return &ScreenRepo{pool: pool}
}

func (r *ScreenRepo) CreateScreen(ctx context.Context, req domain.CreateScreenRequest) (*domain.Screen, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create screen tx: %w", err)
	}
	defer tx.Rollback(ctx)

	const insertScreenQuery = `
		INSERT INTO screens (theatre_id, screen_name)
		VALUES ($1, $2)
		RETURNING id, theatre_id, screen_name, created_at`

	var screen domain.Screen
	err = tx.QueryRow(ctx, insertScreenQuery, req.TheatreID, req.ScreenName).Scan(
		&screen.ID,
		&screen.TheatreID,
		&screen.ScreenName,
		&screen.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create screen: %w", mapPgError(err))
	}

	if len(req.Seats) > 0 {
		const insertSeatQuery = `
			INSERT INTO seats (screen_id, row_label, seat_number, seat_type)
			VALUES ($1, $2, $3, $4)
			RETURNING id, screen_id, row_label, seat_number, seat_type`

		screen.Seats = make([]domain.Seat, 0, len(req.Seats))
		for _, s := range req.Seats {
			var seat domain.Seat
			err = tx.QueryRow(ctx, insertSeatQuery, screen.ID, s.RowLabel, s.SeatNumber, s.SeatType).Scan(
				&seat.ID,
				&seat.ScreenID,
				&seat.RowLabel,
				&seat.SeatNumber,
				&seat.SeatType,
			)
			if err != nil {
				return nil, fmt.Errorf("create seat %s-%d: %w", s.RowLabel, s.SeatNumber, mapPgError(err))
			}
			screen.Seats = append(screen.Seats, seat)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create screen tx: %w", err)
	}

	return &screen, nil
}

type ShowRepo struct {
	pool *pgxpool.Pool
}

func NewShowRepo(pool *pgxpool.Pool) *ShowRepo {
	return &ShowRepo{pool: pool}
}

func (r *ShowRepo) CreateShow(ctx context.Context, req domain.CreateShowRequest) (*domain.Show, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create show tx: %w", err)
	}
	defer tx.Rollback(ctx)

	const insertShowQuery = `
		INSERT INTO shows (movie_id, screen_id, start_time, end_time)
		VALUES ($1, $2, $3, $4)
		RETURNING id, movie_id, screen_id, start_time, end_time, created_at`

	var show domain.Show
	err = tx.QueryRow(ctx, insertShowQuery, req.MovieID, req.ScreenID, req.StartTime, req.EndTime).Scan(
		&show.ID,
		&show.MovieID,
		&show.ScreenID,
		&show.StartTime,
		&show.EndTime,
		&show.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert show: %w", mapPgError(err))
	}

	const initShowSeatsQuery = `
		INSERT INTO show_seats (show_id, screen_id, seat_id, status, price)
		SELECT $2, screen_id, id, 'available', $3
		FROM seats
		WHERE screen_id = $1`

	tag, err := tx.Exec(ctx, initShowSeatsQuery, req.ScreenID, show.ID, *req.Price)
	if err != nil {
		return nil, fmt.Errorf("initialize show seats: %w", mapPgError(err))
	}
	show.SeatsInitialized = tag.RowsAffected()

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create show tx: %w", err)
	}

	return &show, nil
}

func mapPgError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505":
		return domain.ErrConflict
	case "23503":
		return domain.ErrReferenceNotFound
	default:
		return err
	}
}

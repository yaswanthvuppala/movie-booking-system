package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
		INSERT INTO movies (title, description, duration_minutes, language, release_date, poster_url)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5::date, NULLIF($6, ''))
		RETURNING id, title, COALESCE(description, ''), duration_minutes, language, release_date, COALESCE(poster_url, ''), created_at`

	var movie domain.Movie
	err := r.pool.QueryRow(
		ctx,
		query,
		req.Title,
		req.Description,
		req.DurationMinutes,
		req.Language,
		req.ReleaseDate,
		req.PosterURL,
	).Scan(
		&movie.ID,
		&movie.Title,
		&movie.Description,
		&movie.DurationMinutes,
		&movie.Language,
		&movie.ReleaseDate,
		&movie.PosterURL,
		&movie.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create movie: %w", mapPgError(err))
	}

	return &movie, nil
}

func (r *MovieRepo) ListMovies(ctx context.Context, city string) ([]domain.Movie, error) {
	city = strings.TrimSpace(city)

	const query = `
		SELECT m.id, m.title, COALESCE(m.description, ''), m.duration_minutes, m.language, m.release_date, COALESCE(m.poster_url, ''), m.created_at
		FROM movies m
		WHERE $1 = '' OR EXISTS (
			SELECT 1
			FROM shows s
			JOIN screens sc ON sc.id = s.screen_id
			JOIN theatres t ON t.id = sc.theatre_id
			WHERE s.movie_id = m.id
			  AND LOWER(t.city) = LOWER($1)
		)
		ORDER BY m.release_date DESC NULLS LAST, m.title ASC`

	rows, err := r.pool.Query(ctx, query, city)
	if err != nil {
		return nil, fmt.Errorf("list movies: %w", err)
	}
	defer rows.Close()

	movies := make([]domain.Movie, 0)
	for rows.Next() {
		var m domain.Movie
		if err := rows.Scan(
			&m.ID,
			&m.Title,
			&m.Description,
			&m.DurationMinutes,
			&m.Language,
			&m.ReleaseDate,
			&m.PosterURL,
			&m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan movie: %w", err)
		}
		movies = append(movies, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate movies: %w", err)
	}

	return movies, nil
}

func (r *MovieRepo) UpdatePosterURL(ctx context.Context, movieID uuid.UUID, posterURL string) (*domain.Movie, error) {
	const query = `
		UPDATE movies
		SET poster_url = $2
		WHERE id = $1
		RETURNING id, title, COALESCE(description, ''), duration_minutes, language, release_date, COALESCE(poster_url, ''), created_at`

	var movie domain.Movie
	err := r.pool.QueryRow(ctx, query, movieID, posterURL).Scan(
		&movie.ID,
		&movie.Title,
		&movie.Description,
		&movie.DurationMinutes,
		&movie.Language,
		&movie.ReleaseDate,
		&movie.PosterURL,
		&movie.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update movie poster_url: %w", mapPgError(err))
	}

	return &movie, nil
}

type TheatreRepo struct {
	pool *pgxpool.Pool
}

func NewTheatreRepo(pool *pgxpool.Pool) *TheatreRepo {
	return &TheatreRepo{pool: pool}
}

func (r *TheatreRepo) CreateTheatre(ctx context.Context, partnerID uuid.UUID, req domain.CreateTheatreRequest) (*domain.Theatre, error) {
	const query = `
		INSERT INTO theatres (partner_id, name, address, city, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, partner_id, name, address, city, status, created_at`

	var theatre domain.Theatre
	err := r.pool.QueryRow(ctx, query, partnerID, req.Name, req.Address, req.City, domain.TheatreStatusPendingApproval).Scan(
		&theatre.ID,
		&theatre.PartnerID,
		&theatre.Name,
		&theatre.Address,
		&theatre.City,
		&theatre.Status,
		&theatre.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create theatre: %w", mapPgError(err))
	}

	return &theatre, nil
}

func (r *TheatreRepo) GetTheatreByID(ctx context.Context, theatreID uuid.UUID) (*domain.Theatre, error) {
	const query = `
		SELECT id, partner_id, name, address, city, status, created_at
		FROM theatres
		WHERE id = $1`

	var theatre domain.Theatre
	err := r.pool.QueryRow(ctx, query, theatreID).Scan(
		&theatre.ID,
		&theatre.PartnerID,
		&theatre.Name,
		&theatre.Address,
		&theatre.City,
		&theatre.Status,
		&theatre.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get theatre by id: %w", err)
	}

	return &theatre, nil
}

func (r *TheatreRepo) UpdateTheatreStatus(ctx context.Context, theatreID uuid.UUID, status string) (*domain.Theatre, error) {
	const query = `
		UPDATE theatres
		SET status = $2
		WHERE id = $1
		RETURNING id, partner_id, name, address, city, status, created_at`

	var theatre domain.Theatre
	err := r.pool.QueryRow(ctx, query, theatreID, status).Scan(
		&theatre.ID,
		&theatre.PartnerID,
		&theatre.Name,
		&theatre.Address,
		&theatre.City,
		&theatre.Status,
		&theatre.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("update theatre status: %w", mapPgError(err))
	}

	return &theatre, nil
}

func (r *TheatreRepo) ListTheatresByPartner(ctx context.Context, partnerID uuid.UUID) ([]domain.Theatre, error) {
	const query = `
		SELECT id, partner_id, name, address, city, status, created_at
		FROM theatres
		WHERE partner_id = $1
		ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, query, partnerID)
	if err != nil {
		return nil, fmt.Errorf("list partner theatres: %w", err)
	}

	theatres := make([]domain.Theatre, 0)
	for rows.Next() {
		var t domain.Theatre
		if err := rows.Scan(&t.ID, &t.PartnerID, &t.Name, &t.Address, &t.City, &t.Status, &t.CreatedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan theatre: %w", err)
		}
		theatres = append(theatres, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate partner theatres: %w", err)
	}
	rows.Close()

	for i := range theatres {
		sRows, err := r.pool.Query(
			ctx,
			`SELECT id, theatre_id, screen_name, created_at FROM screens WHERE theatre_id = $1 ORDER BY screen_name ASC`,
			theatres[i].ID,
		)
		if err != nil {
			return nil, fmt.Errorf("list screens for theatre: %w", err)
		}
		screens := make([]domain.Screen, 0)
		for sRows.Next() {
			var sc domain.Screen
			if err := sRows.Scan(&sc.ID, &sc.TheatreID, &sc.ScreenName, &sc.CreatedAt); err != nil {
				sRows.Close()
				return nil, fmt.Errorf("scan screen: %w", err)
			}
			screens = append(screens, sc)
		}
		if err := sRows.Err(); err != nil {
			sRows.Close()
			return nil, fmt.Errorf("iterate screens: %w", err)
		}
		sRows.Close()

		for j := range screens {
			cRows, err := r.pool.Query(
				ctx,
				`SELECT seat_type, COUNT(*) FROM seats WHERE screen_id = $1 GROUP BY seat_type`,
				screens[j].ID,
			)
			if err != nil {
				return nil, fmt.Errorf("count screen seats: %w", err)
			}
			counts := make(map[string]int)
			total := 0
			for cRows.Next() {
				var seatType string
				var cnt int
				if err := cRows.Scan(&seatType, &cnt); err != nil {
					cRows.Close()
					return nil, fmt.Errorf("scan seat count: %w", err)
				}
				counts[seatType] = cnt
				total += cnt
			}
			if err := cRows.Err(); err != nil {
				cRows.Close()
				return nil, fmt.Errorf("iterate seat counts: %w", err)
			}
			cRows.Close()
			screens[j].SeatCounts = counts
			screens[j].TotalSeats = total
		}

		theatres[i].Screens = screens
	}

	return theatres, nil
}

func (r *TheatreRepo) ListAllTheatres(ctx context.Context) ([]domain.Theatre, error) {
	const query = `
		SELECT id, partner_id, name, address, city, status, created_at
		FROM theatres
		ORDER BY (status = 'PENDING_APPROVAL') DESC, created_at DESC`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list all theatres: %w", err)
	}
	defer rows.Close()

	theatres := make([]domain.Theatre, 0)
	for rows.Next() {
		var t domain.Theatre
		if err := rows.Scan(&t.ID, &t.PartnerID, &t.Name, &t.Address, &t.City, &t.Status, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan theatre: %w", err)
		}
		theatres = append(theatres, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate theatres: %w", err)
	}

	return theatres, nil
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

func (r *ScreenRepo) GetTheatreByScreenID(ctx context.Context, screenID uuid.UUID) (*domain.Theatre, error) {
	const query = `
		SELECT t.id, t.partner_id, t.name, t.address, t.city, t.status, t.created_at
		FROM screens s
		JOIN theatres t ON t.id = s.theatre_id
		WHERE s.id = $1`

	var theatre domain.Theatre
	err := r.pool.QueryRow(ctx, query, screenID).Scan(
		&theatre.ID,
		&theatre.PartnerID,
		&theatre.Name,
		&theatre.Address,
		&theatre.City,
		&theatre.Status,
		&theatre.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get theatre by screen id: %w", err)
	}

	return &theatre, nil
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

	// Serialize concurrent show scheduling on the same screen and verify screen exists.
	var lockedScreenID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM screens WHERE id = $1 FOR UPDATE`, req.ScreenID).Scan(&lockedScreenID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrReferenceNotFound
		}
		return nil, fmt.Errorf("lock screen for show scheduling: %w", err)
	}

	var hasOverlap bool
	const overlapQuery = `
		SELECT EXISTS (
			SELECT 1
			FROM shows
			WHERE screen_id = $1
			  AND start_time < $3
			  AND end_time > $2
		)`
	if err := tx.QueryRow(ctx, overlapQuery, req.ScreenID, req.StartTime, req.EndTime).Scan(&hasOverlap); err != nil {
		return nil, fmt.Errorf("check show time overlap: %w", err)
	}
	if hasOverlap {
		return nil, domain.ErrShowTimeOverlap
	}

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

	regularPrice, premiumPrice, reclinerPrice := req.ResolvePrices()

	const initShowSeatsQuery = `
		INSERT INTO show_seats (show_id, screen_id, seat_id, status, price)
		SELECT $2, screen_id, id, 'available',
		       CASE seat_type
		           WHEN 'regular'  THEN $3::numeric
		           WHEN 'premium'  THEN $4::numeric
		           WHEN 'recliner' THEN $5::numeric
		           ELSE $3::numeric
		       END
		FROM seats
		WHERE screen_id = $1`

	tag, err := tx.Exec(ctx, initShowSeatsQuery, req.ScreenID, show.ID, regularPrice, premiumPrice, reclinerPrice)
	if err != nil {
		return nil, fmt.Errorf("initialize show seats: %w", mapPgError(err))
	}
	show.SeatsInitialized = tag.RowsAffected()

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create show tx: %w", err)
	}

	return &show, nil
}

func (r *ShowRepo) ListShowsByMovie(ctx context.Context, movieID uuid.UUID, city string) ([]domain.ShowDetails, error) {
	city = strings.TrimSpace(city)

	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM movies WHERE id = $1)`, movieID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check movie exists: %w", err)
	}
	if !exists {
		return nil, domain.ErrNotFound
	}

	const query = `
		SELECT s.id, s.movie_id, s.screen_id, sc.screen_name,
		       t.id, t.name, t.address, t.city,
		       s.start_time, s.end_time
		FROM shows s
		JOIN screens sc ON sc.id = s.screen_id
		JOIN theatres t ON t.id = sc.theatre_id
		WHERE s.movie_id = $1
		  AND ($2 = '' OR LOWER(t.city) = LOWER($2))
		ORDER BY s.start_time ASC`

	rows, err := r.pool.Query(ctx, query, movieID, city)
	if err != nil {
		return nil, fmt.Errorf("list shows by movie: %w", err)
	}
	defer rows.Close()

	shows := make([]domain.ShowDetails, 0)
	for rows.Next() {
		var s domain.ShowDetails
		if err := rows.Scan(
			&s.ID,
			&s.MovieID,
			&s.ScreenID,
			&s.ScreenName,
			&s.TheatreID,
			&s.TheatreName,
			&s.TheatreAddress,
			&s.City,
			&s.StartTime,
			&s.EndTime,
		); err != nil {
			return nil, fmt.Errorf("scan show details: %w", err)
		}
		shows = append(shows, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate shows: %w", err)
	}

	return shows, nil
}

func (r *ShowRepo) ListSeatsByShow(ctx context.Context, showID uuid.UUID) ([]domain.ShowSeat, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM shows WHERE id = $1)`, showID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check show exists: %w", err)
	}
	if !exists {
		return nil, domain.ErrNotFound
	}

	const query = `
		SELECT ss.id, ss.show_id, ss.seat_id,
		       st.row_label, st.seat_number, st.seat_type,
		       CASE
		           WHEN ss.status = 'held' AND ss.held_until < NOW() THEN 'available'
		           ELSE ss.status
		       END AS status,
		       ss.price::float8,
		       CASE
		           WHEN ss.status = 'held' AND ss.held_until < NOW() THEN NULL
		           ELSE ss.held_until
		       END AS held_until
		FROM show_seats ss
		JOIN seats st ON st.id = ss.seat_id
		WHERE ss.show_id = $1
		ORDER BY st.row_label ASC, st.seat_number ASC`

	rows, err := r.pool.Query(ctx, query, showID)
	if err != nil {
		return nil, fmt.Errorf("list seats by show: %w", err)
	}
	defer rows.Close()

	seats := make([]domain.ShowSeat, 0)
	for rows.Next() {
		var seat domain.ShowSeat
		if err := rows.Scan(
			&seat.ID,
			&seat.ShowID,
			&seat.SeatID,
			&seat.RowLabel,
			&seat.SeatNumber,
			&seat.SeatType,
			&seat.Status,
			&seat.Price,
			&seat.HeldUntil,
		); err != nil {
			return nil, fmt.Errorf("scan show seat: %w", err)
		}
		seats = append(seats, seat)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate show seats: %w", err)
	}

	return seats, nil
}

type CityRepo struct {
	pool *pgxpool.Pool
}

func NewCityRepo(pool *pgxpool.Pool) *CityRepo {
	return &CityRepo{pool: pool}
}

func (r *CityRepo) CreateCity(ctx context.Context, name string) (*domain.City, error) {
	const query = `
		INSERT INTO cities (name)
		VALUES ($1)
		RETURNING id, name, created_at`

	var city domain.City
	err := r.pool.QueryRow(ctx, query, strings.TrimSpace(name)).Scan(&city.ID, &city.Name, &city.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create city: %w", mapPgError(err))
	}
	return &city, nil
}

func (r *CityRepo) ListCities(ctx context.Context) ([]domain.City, error) {
	const query = `
		SELECT id, name, created_at
		FROM cities
		ORDER BY LOWER(name) ASC`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list cities: %w", err)
	}
	defer rows.Close()

	cities := make([]domain.City, 0)
	for rows.Next() {
		var c domain.City
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan city: %w", err)
		}
		cities = append(cities, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cities: %w", err)
	}
	return cities, nil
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

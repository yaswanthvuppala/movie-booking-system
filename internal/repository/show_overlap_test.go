package repository

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"movie-booking-system/internal/domain"
)

func TestShowRepo_CreateShowOverlapPrevention(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping PostgreSQL show overlap test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	_ = godotenv.Load("../../.env")
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	user := os.Getenv("DB_USER")
	pass := os.Getenv("DB_PASSWORD")
	name := os.Getenv("DB_NAME")
	ssl := os.Getenv("DB_SSLMODE")
	if host == "" || port == "" || user == "" || name == "" {
		t.Skip("database configuration not found in ../../.env")
	}
	if ssl == "" {
		ssl = "disable"
	}

	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, pass),
		Host:   net.JoinHostPort(host, port),
		Path:   name,
	}
	q := u.Query()
	q.Set("sslmode", ssl)
	u.RawQuery = q.Encode()

	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatalf("failed to create pgx pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping test; PostgreSQL unavailable: %v", err)
	}

	tag := uuid.NewString()[:8]
	partnerID := uuid.New()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO users (id, name, email, password_hash, role) VALUES ($1, 'Overlap Partner', $2, 'unused', 'PARTNER')`,
		partnerID,
		fmt.Sprintf("overlap_partner_%s@test.local", tag),
	); err != nil {
		t.Fatalf("seed partner: %v", err)
	}

	var movieID, theatreID, screenID uuid.UUID
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO movies (title, duration_minutes, language) VALUES ($1, 120, 'English') RETURNING id`,
		"Overlap Test Movie "+tag,
	).Scan(&movieID); err != nil {
		t.Fatalf("seed movie: %v", err)
	}
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO theatres (partner_id, name, address, city, status) VALUES ($1, $2, 'Addr', 'Bangalore', 'ACTIVE') RETURNING id`,
		partnerID,
		"Overlap Theatre "+tag,
	).Scan(&theatreID); err != nil {
		t.Fatalf("seed theatre: %v", err)
	}
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO screens (theatre_id, screen_name) VALUES ($1, 'Screen 1') RETURNING id`,
		theatreID,
	).Scan(&screenID); err != nil {
		t.Fatalf("seed screen: %v", err)
	}
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO seats (screen_id, row_label, seat_number, seat_type) VALUES ($1, 'A', 1, 'regular'), ($1, 'B', 1, 'premium')`,
		screenID,
	); err != nil {
		t.Fatalf("seed seats: %v", err)
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM show_seats WHERE screen_id = $1`, screenID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM shows WHERE screen_id = $1`, screenID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM theatres WHERE id = $1`, theatreID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM movies WHERE id = $1`, movieID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = $1`, partnerID)
	})

	repo := NewShowRepo(pool)
	regPrice := 200.0
	premPrice := 350.0
	prices := &domain.SeatClassPrices{Regular: &regPrice, Premium: &premPrice}

	base := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Minute)
	show1, err := repo.CreateShow(ctx, domain.CreateShowRequest{
		MovieID:    movieID,
		ScreenID:   screenID,
		StartTime:  base,
		EndTime:    base.Add(2 * time.Hour),
		SeatPrices: prices,
	})
	if err != nil {
		t.Fatalf("CreateShow show1 failed: %v", err)
	}
	if show1.SeatsInitialized != 2 {
		t.Fatalf("expected 2 initialized seats, got %d", show1.SeatsInitialized)
	}

	// Exact same or overlapping window must fail with ErrShowTimeOverlap.
	_, err = repo.CreateShow(ctx, domain.CreateShowRequest{
		MovieID:    movieID,
		ScreenID:   screenID,
		StartTime:  base.Add(30 * time.Minute),
		EndTime:    base.Add(150 * time.Minute),
		SeatPrices: prices,
	})
	if !errors.Is(err, domain.ErrShowTimeOverlap) {
		t.Fatalf("expected ErrShowTimeOverlap, got %v", err)
	}

	// Back-to-back show starting exactly when show1 ends must succeed.
	show2, err := repo.CreateShow(ctx, domain.CreateShowRequest{
		MovieID:    movieID,
		ScreenID:   screenID,
		StartTime:  base.Add(2 * time.Hour),
		EndTime:    base.Add(4 * time.Hour),
		SeatPrices: prices,
	})
	if err != nil {
		t.Fatalf("expected back-to-back show to succeed, got %v", err)
	}
	if show2.ID == uuid.Nil {
		t.Fatalf("expected non-nil show2 ID")
	}
}

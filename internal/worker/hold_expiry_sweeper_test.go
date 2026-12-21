package worker_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/service"
	"movie-booking-system/internal/worker"
)

func TestHoldExpirySweeper_NilPoolAndGracefulStop(t *testing.T) {
	sweeper := worker.NewHoldExpirySweeper(nil, nil, nil, 10*time.Millisecond)
	released, err := sweeper.SweepExpiredHolds(context.Background())
	if err != nil || released != 0 {
		t.Fatalf("expected (0, nil) with nil pool, got (%d, %v)", released, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sweeper.Start(ctx)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("HoldExpirySweeper.Start did not exit promptly")
	}
}

func TestHoldExpirySweeper_ReleasesExpiredHoldsInvalidatesCacheAndPublishes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping PostgreSQL + Redis hold expiry sweeper integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	connStr := os.Getenv("TEST_DATABASE_URL")
	if connStr == "" {
		_ = godotenv.Load("../../.env")
		host := os.Getenv("DB_HOST")
		port := os.Getenv("DB_PORT")
		user := os.Getenv("DB_USER")
		pass := os.Getenv("DB_PASSWORD")
		name := os.Getenv("DB_NAME")
		ssl := os.Getenv("DB_SSLMODE")
		if host == "" || port == "" || user == "" || name == "" {
			t.Skip("database configuration not found")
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
		connStr = u.String()
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Skipf("skipping test; failed to create pgx pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("skipping test; PostgreSQL unavailable: %v", err)
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6380"
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         redisAddr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		pool.Close()
		t.Skipf("skipping test; Redis unavailable at %s: %v", redisAddr, err)
	}

	tag := uuid.NewString()[:8]
	partnerID := uuid.New()
	holderID := uuid.New()
	var movieID, theatreID, screenID, showID, expiredSeatID, activeSeatID uuid.UUID

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		if showID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM show_seats WHERE show_id = $1`, showID)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM shows WHERE id = $1`, showID)
			_ = rdb.Del(cleanCtx, fmt.Sprintf("seatmap:%s", showID)).Err()
		}
		if theatreID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM theatres WHERE id = $1`, theatreID)
		}
		if movieID != uuid.Nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM movies WHERE id = $1`, movieID)
		}
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id IN ($1, $2)`, partnerID, holderID)
		_ = rdb.Close()
		pool.Close()
	})

	if _, err := pool.Exec(ctx,
		`INSERT INTO users (id, name, email, password_hash, role) VALUES ($1, 'Sweep Partner', $2, 'unused', 'PARTNER'), ($3, 'Sweep Customer', $4, 'unused', 'CUSTOMER')`,
		partnerID, fmt.Sprintf("sw_partner_%s@test.local", tag),
		holderID, fmt.Sprintf("sw_cust_%s@test.local", tag),
	); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO movies (title, duration_minutes, language) VALUES ($1, 120, 'English') RETURNING id`,
		"Sweep Movie "+tag,
	).Scan(&movieID); err != nil {
		t.Fatalf("seed movie: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO theatres (partner_id, name, address, city, status) VALUES ($1, $2, 'Addr', 'Bangalore', 'ACTIVE') RETURNING id`,
		partnerID, "Sweep Theatre "+tag,
	).Scan(&theatreID); err != nil {
		t.Fatalf("seed theatre: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO screens (theatre_id, screen_name) VALUES ($1, 'Screen 1') RETURNING id`,
		theatreID,
	).Scan(&screenID); err != nil {
		t.Fatalf("seed screen: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO seats (screen_id, row_label, seat_number, seat_type) VALUES ($1, 'A', 1, 'regular') RETURNING id`,
		screenID,
	).Scan(&expiredSeatID); err != nil {
		t.Fatalf("seed expired seat: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO seats (screen_id, row_label, seat_number, seat_type) VALUES ($1, 'A', 2, 'regular') RETURNING id`,
		screenID,
	).Scan(&activeSeatID); err != nil {
		t.Fatalf("seed active seat: %v", err)
	}
	start := time.Now().UTC().Add(24 * time.Hour)
	if err := pool.QueryRow(ctx,
		`INSERT INTO shows (movie_id, screen_id, start_time, end_time) VALUES ($1, $2, $3, $4) RETURNING id`,
		movieID, screenID, start, start.Add(2*time.Hour),
	).Scan(&showID); err != nil {
		t.Fatalf("seed show: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO show_seats (show_id, screen_id, seat_id, status, price, held_by, held_until)
		 VALUES ($1, $2, $3, 'held', 250.00, $5, now() - interval '10 seconds'),
		        ($1, $2, $4, 'held', 250.00, $5, now() + interval '5 minutes')`,
		showID, screenID, expiredSeatID, activeSeatID, holderID,
	); err != nil {
		t.Fatalf("seed show_seats: %v", err)
	}

	cacheKey := fmt.Sprintf("seatmap:%s", showID)
	if err := rdb.Set(ctx, cacheKey, `[]`, time.Minute).Err(); err != nil {
		t.Fatalf("seed seatmap cache: %v", err)
	}

	channel := service.SeatUpdatesChannel(showID)
	pubsub := rdb.Subscribe(ctx, channel)
	defer func() {
		_ = pubsub.Unsubscribe(context.Background(), channel)
		_ = pubsub.Close()
	}()
	if _, err := pubsub.Receive(ctx); err != nil {
		t.Fatalf("subscribe ack failed: %v", err)
	}
	msgCh := pubsub.Channel()

	publisher := service.NewRedisSeatEventPublisher(rdb)
	sweeper := worker.NewHoldExpirySweeper(pool, rdb, publisher, 5*time.Second)

	released, err := sweeper.SweepExpiredHolds(ctx)
	if err != nil {
		t.Fatalf("SweepExpiredHolds failed: %v", err)
	}
	if released < 1 {
		t.Fatalf("expected at least 1 released expired seat, got %d", released)
	}

	// Verify expired seat is available with NULL holder/expiry.
	var expStatus string
	var expHeldBy *uuid.UUID
	var expHeldUntil *time.Time
	if err := pool.QueryRow(ctx,
		`SELECT status, held_by, held_until FROM show_seats WHERE show_id = $1 AND seat_id = $2`,
		showID, expiredSeatID,
	).Scan(&expStatus, &expHeldBy, &expHeldUntil); err != nil {
		t.Fatalf("query expired seat: %v", err)
	}
	if expStatus != "available" || expHeldBy != nil || expHeldUntil != nil {
		t.Fatalf("expected expired seat to be released, got status=%s held_by=%v held_until=%v", expStatus, expHeldBy, expHeldUntil)
	}

	// Verify active held seat was untouched.
	var actStatus string
	if err := pool.QueryRow(ctx,
		`SELECT status FROM show_seats WHERE show_id = $1 AND seat_id = $2`,
		showID, activeSeatID,
	).Scan(&actStatus); err != nil {
		t.Fatalf("query active seat: %v", err)
	}
	if actStatus != "held" {
		t.Fatalf("expected active held seat to stay held, got %s", actStatus)
	}

	// Verify Redis seatmap cache invalidation.
	exists, err := rdb.Exists(ctx, cacheKey).Result()
	if err != nil {
		t.Fatalf("check seatmap cache existence: %v", err)
	}
	if exists != 0 {
		t.Fatalf("expected seatmap cache %s to be deleted", cacheKey)
	}

	// Verify Pub/Sub broadcast.
	select {
	case msg := <-msgCh:
		var evt service.SeatUpdateEvent
		if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
			t.Fatalf("unmarshal event: %v", err)
		}
		if evt.ShowID != showID || evt.Status != "available" || len(evt.SeatIDs) != 1 || evt.SeatIDs[0] != expiredSeatID || evt.HeldUntil != nil {
			t.Fatalf("unexpected sweeper event: %+v", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for sweeper seat_update event")
	}
}

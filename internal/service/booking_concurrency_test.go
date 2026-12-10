package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/lock"
	"movie-booking-system/internal/repository"
)

func TestBookingConcurrency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping PostgreSQL and Redis integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool := openTestPool(t, ctx)
	defer pool.Close()

	rdb := openTestRedis(t, ctx)
	defer rdb.Close()

	bookingRepo := repository.NewBookingRepo(pool)
	lockProvider := lock.NewRedisSeatLockProvider(rdb)
	bookingService := NewBookingService(bookingRepo, lockProvider, rdb)

	env := seedConcurrencyTestData(t, ctx, pool)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		clearShowRedisKeys(cleanupCtx, rdb, env.showID, env.seatF6, env.seatF7)
	})

	t.Run("TestConcurrentSingleSeatStampede", func(t *testing.T) {
		resetShowState(t, ctx, pool, rdb, env.showID, env.seatF6, env.seatF7)

		var wins int32
		var conflicts int32
		var unexpectedErrs int32

		startCh := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(len(env.userIDs))

		for _, uid := range env.userIDs {
			userID := uid
			go func() {
				defer wg.Done()
				<-startCh

				_, err := bookingService.HoldSeats(ctx, userID, env.showID, []uuid.UUID{env.seatF7})
				switch {
				case err == nil:
					atomic.AddInt32(&wins, 1)
				case errors.Is(err, domain.ErrSeatsUnavailable):
					atomic.AddInt32(&conflicts, 1)
				default:
					atomic.AddInt32(&unexpectedErrs, 1)
					t.Errorf("unexpected HoldSeats error for user %s: %v", userID, err)
				}
			}()
		}

		// Release all 1,000 goroutines simultaneously.
		close(startCh)
		wg.Wait()

		if got := atomic.LoadInt32(&unexpectedErrs); got != 0 {
			t.Fatalf("expected 0 unexpected errors, got %d", got)
		}
		if got := atomic.LoadInt32(&wins); got != 1 {
			t.Fatalf("expected atomic wins == 1, got %d", got)
		}
		if got := atomic.LoadInt32(&conflicts); got != 999 {
			t.Fatalf("expected atomic conflicts == 999, got %d", got)
		}
	})

	t.Run("TestAllOrNothingGroupHold", func(t *testing.T) {
		resetShowState(t, ctx, pool, rdb, env.showID, env.seatF6, env.seatF7)

		user1 := env.userIDs[0]
		user2 := env.userIDs[1]

		booking1, err := bookingService.HoldSeats(ctx, user1, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("user 1 failed to hold F7: %v", err)
		}
		if booking1.Status != domain.BookingStatusPending {
			t.Fatalf("expected user 1 booking status PENDING, got %s", booking1.Status)
		}

		_, err = bookingService.HoldSeats(ctx, user2, env.showID, []uuid.UUID{env.seatF6, env.seatF7})
		if !errors.Is(err, domain.ErrSeatsUnavailable) {
			t.Fatalf("expected ErrSeatsUnavailable for user 2, got %v", err)
		}

		var status string
		var heldBy *uuid.UUID
		var heldUntil *time.Time
		err = pool.QueryRow(
			ctx,
			`SELECT status, held_by, held_until FROM show_seats WHERE show_id = $1 AND seat_id = $2`,
			env.showID,
			env.seatF6,
		).Scan(&status, &heldBy, &heldUntil)
		if err != nil {
			t.Fatalf("failed to query seat F6: %v", err)
		}
		if status != "available" || heldBy != nil || heldUntil != nil {
			t.Fatalf("expected seat F6 to remain available (held_by=nil, held_until=nil), got status=%s held_by=%v held_until=%v", status, heldBy, heldUntil)
		}
	})

	t.Run("TestExpiredHoldMidPayment", func(t *testing.T) {
		resetShowState(t, ctx, pool, rdb, env.showID, env.seatF6, env.seatF7)

		user1 := env.userIDs[0]
		user2 := env.userIDs[1]

		booking1, err := bookingService.HoldSeats(ctx, user1, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("user 1 failed to hold F7: %v", err)
		}

		// Force User 1's hold to expire in both PostgreSQL and Redis.
		if _, err := pool.Exec(
			ctx,
			`UPDATE show_seats SET held_until = now() - interval '1 minute' WHERE show_id = $1 AND seat_id = $2`,
			env.showID,
			env.seatF7,
		); err != nil {
			t.Fatalf("failed to expire hold in DB: %v", err)
		}
		if err := rdb.Del(ctx, fmt.Sprintf("seat:%s:%s", env.showID, env.seatF7)).Err(); err != nil {
			t.Fatalf("failed to expire hold in Redis: %v", err)
		}

		booking2, err := bookingService.HoldSeats(ctx, user2, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("user 2 failed to claim expired F7: %v", err)
		}

		// User 1 attempts to confirm after hold expiration and takeover.
		_, err = bookingService.ConfirmBooking(ctx, user1, booking1.ID)
		if !errors.Is(err, domain.ErrBookingExpired) {
			t.Fatalf("expected ErrBookingExpired for user 1, got %v", err)
		}

		var booking1Status string
		if err := pool.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, booking1.ID).Scan(&booking1Status); err != nil {
			t.Fatalf("failed to verify booking1 status: %v", err)
		}
		if booking1Status != domain.BookingStatusExpired {
			t.Fatalf("expected booking1 status EXPIRED in DB, got %s", booking1Status)
		}

		// User 2 confirms their valid hold.
		confirmed, err := bookingService.ConfirmBooking(ctx, user2, booking2.ID)
		if err != nil {
			t.Fatalf("user 2 ConfirmBooking failed: %v", err)
		}
		if confirmed.Status != domain.BookingStatusConfirmed {
			t.Fatalf("expected booking2 status CONFIRMED, got %s", confirmed.Status)
		}

		var seatStatus string
		if err := pool.QueryRow(
			ctx,
			`SELECT status FROM show_seats WHERE show_id = $1 AND seat_id = $2`,
			env.showID,
			env.seatF7,
		).Scan(&seatStatus); err != nil {
			t.Fatalf("failed to verify F7 status: %v", err)
		}
		if seatStatus != "booked" {
			t.Fatalf("expected F7 status booked, got %s", seatStatus)
		}
	})

	t.Run("TestRedisFlushMidHoldPostgresGuard", func(t *testing.T) {
		resetShowState(t, ctx, pool, rdb, env.showID, env.seatF6, env.seatF7)

		user1 := env.userIDs[0]
		user2 := env.userIDs[1]
		seatLockKey := fmt.Sprintf("seat:%s:%s", env.showID, env.seatF7)
		seatMapKey := seatMapCacheKey(env.showID)

		// Pre-populate cached seat map to verify HoldSeats invalidates it.
		if err := rdb.Set(ctx, seatMapKey, "[]", 10*time.Second).Err(); err != nil {
			t.Fatalf("failed to seed seatmap cache: %v", err)
		}

		booking1, err := bookingService.HoldSeats(ctx, user1, env.showID, []uuid.UUID{env.seatF7})
		if err != nil {
			t.Fatalf("user 1 failed to hold F7: %v", err)
		}

		if exists, err := rdb.Exists(ctx, seatMapKey).Result(); err != nil || exists != 0 {
			t.Fatalf("expected seatmap cache key to be deleted after HoldSeats, exists=%d err=%v", exists, err)
		}
		if exists, err := rdb.Exists(ctx, seatLockKey).Result(); err != nil || exists != 1 {
			t.Fatalf("expected Redis lock key to exist after HoldSeats, exists=%d err=%v", exists, err)
		}

		// Simulate total Redis state loss mid-hold.
		if err := rdb.FlushDB(ctx).Err(); err != nil {
			t.Fatalf("failed to FLUSHDB Redis: %v", err)
		}

		// User 2 acquires the Redis lock (since Redis was flushed) but MUST be blocked by PostgreSQL.
		_, err = bookingService.HoldSeats(ctx, user2, env.showID, []uuid.UUID{env.seatF7})
		if !errors.Is(err, domain.ErrSeatsUnavailable) {
			t.Fatalf("expected ErrSeatsUnavailable from PostgreSQL guard after FLUSHDB, got %v", err)
		}

		// Compensation UnlockAll must have cleaned up User 2's temporary Redis lock.
		if exists, err := rdb.Exists(ctx, seatLockKey).Result(); err != nil || exists != 0 {
			t.Fatalf("expected compensating UnlockAll to remove Redis lock key, exists=%d err=%v", exists, err)
		}

		// Verify User 1 still owns the hold in PostgreSQL and can confirm it.
		var heldBy uuid.UUID
		var seatStatus string
		if err := pool.QueryRow(
			ctx,
			`SELECT status, held_by FROM show_seats WHERE show_id = $1 AND seat_id = $2`,
			env.showID,
			env.seatF7,
		).Scan(&seatStatus, &heldBy); err != nil {
			t.Fatalf("failed to query F7 state: %v", err)
		}
		if seatStatus != "held" || heldBy != user1 {
			t.Fatalf("expected F7 to remain held by user1 (%s), got status=%s held_by=%s", user1, seatStatus, heldBy)
		}

		confirmed, err := bookingService.ConfirmBooking(ctx, user1, booking1.ID)
		if err != nil {
			t.Fatalf("user 1 ConfirmBooking failed after FLUSHDB: %v", err)
		}
		if confirmed.Status != domain.BookingStatusConfirmed {
			t.Fatalf("expected booking1 status CONFIRMED, got %s", confirmed.Status)
		}
	})
}

type testSeed struct {
	movieID   uuid.UUID
	partnerID uuid.UUID
	theatreID uuid.UUID
	screenID  uuid.UUID
	showID    uuid.UUID
	seatF6    uuid.UUID
	seatF7    uuid.UUID
	userIDs   []uuid.UUID
}

func openTestPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()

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
			t.Skip("database configuration not found in TEST_DATABASE_URL or ../../.env")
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

	cfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		t.Fatalf("failed to parse test database config: %v", err)
	}
	// Size pool below PostgreSQL default max_connections (100) while allowing high concurrency.
	cfg.MaxConns = 50
	cfg.MinConns = 5

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to create test pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("failed to ping test database: %v", err)
	}
	return pool
}

func seedConcurrencyTestData(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSeed {
	t.Helper()

	var seed testSeed
	runTag := uuid.NewString()[:8]

	seed.partnerID = uuid.New()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO users (id, name, email, password_hash, role)
		 VALUES ($1, 'Test Partner', $2, 'not-used-in-concurrency-test', $3)`,
		seed.partnerID,
		fmt.Sprintf("partner_%s@test.local", runTag),
		string(domain.RolePartner),
	); err != nil {
		t.Fatalf("seed partner user: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO movies (title, description, duration_minutes, language, release_date)
		 VALUES ($1, 'Integration test movie', 120, 'English', '2026-01-01')
		 RETURNING id`,
		"Concurrency Test Movie "+runTag,
	).Scan(&seed.movieID); err != nil {
		t.Fatalf("seed movie: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO theatres (partner_id, name, address, city, status)
		 VALUES ($1, $2, 'Test Address', 'TestCity', 'ACTIVE')
		 RETURNING id`,
		seed.partnerID,
		"Test Theatre "+runTag,
	).Scan(&seed.theatreID); err != nil {
		t.Fatalf("seed theatre: %v", err)
	}

	if err := pool.QueryRow(
		ctx,
		`INSERT INTO screens (theatre_id, screen_name)
		 VALUES ($1, 'Screen Test')
		 RETURNING id`,
		seed.theatreID,
	).Scan(&seed.screenID); err != nil {
		t.Fatalf("seed screen: %v", err)
	}

	// Seed 60 seats: rows A..F, seat numbers 1..10.
	rows := []string{"A", "B", "C", "D", "E", "F"}
	for _, rowLabel := range rows {
		seatType := "regular"
		if rowLabel == "E" || rowLabel == "F" {
			seatType = "premium"
		}
		for num := 1; num <= 10; num++ {
			var seatID uuid.UUID
			if err := pool.QueryRow(
				ctx,
				`INSERT INTO seats (screen_id, row_label, seat_number, seat_type)
				 VALUES ($1, $2, $3, $4)
				 RETURNING id`,
				seed.screenID, rowLabel, num, seatType,
			).Scan(&seatID); err != nil {
				t.Fatalf("seed seat %s%d: %v", rowLabel, num, err)
			}
			if rowLabel == "F" && num == 6 {
				seed.seatF6 = seatID
			}
			if rowLabel == "F" && num == 7 {
				seed.seatF7 = seatID
			}
		}
	}

	startTime := time.Now().UTC().Add(24 * time.Hour)
	endTime := startTime.Add(2 * time.Hour)
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO shows (movie_id, screen_id, start_time, end_time)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id`,
		seed.movieID, seed.screenID, startTime, endTime,
	).Scan(&seed.showID); err != nil {
		t.Fatalf("seed show: %v", err)
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO show_seats (show_id, screen_id, seat_id, status, price)
		 SELECT $2, screen_id, id, 'available', 250.00
		 FROM seats
		 WHERE screen_id = $1`,
		seed.screenID, seed.showID,
	); err != nil {
		t.Fatalf("seed show_seats: %v", err)
	}

	// Bulk-seed 1,000 test users using CopyFrom.
	const totalUsers = 1000
	seed.userIDs = make([]uuid.UUID, totalUsers)
	userRows := make([][]any, totalUsers)
	for i := 0; i < totalUsers; i++ {
		uid := uuid.New()
		seed.userIDs[i] = uid
		userRows[i] = []any{
			uid,
			fmt.Sprintf("Test User %d", i+1),
			fmt.Sprintf("user_%s_%04d@test.local", runTag, i+1),
			"not-used-in-concurrency-test",
			string(domain.RoleCustomer),
		}
	}

	if _, err := pool.CopyFrom(
		ctx,
		pgx.Identifier{"users"},
		[]string{"id", "name", "email", "password_hash", "role"},
		pgx.CopyFromRows(userRows),
	); err != nil {
		t.Fatalf("bulk seed 1000 users: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		_, _ = pool.Exec(cleanupCtx, `DELETE FROM bookings WHERE show_id = $1`, seed.showID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM show_seats WHERE show_id = $1`, seed.showID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM shows WHERE id = $1`, seed.showID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM theatres WHERE id = $1`, seed.theatreID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM movies WHERE id = $1`, seed.movieID)

		userStrings := make([]string, 0, len(seed.userIDs)+1)
		for _, id := range seed.userIDs {
			userStrings = append(userStrings, id.String())
		}
		userStrings = append(userStrings, seed.partnerID.String())
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, userStrings)
	})

	return seed
}

func openTestRedis(t *testing.T, ctx context.Context) *redis.Client {
	t.Helper()

	_ = godotenv.Load("../../.env")
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6380"
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		PoolSize:     64,
		PoolTimeout:  10 * time.Second,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})

	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		t.Skipf("skipping Redis-backed concurrency test; Redis unavailable at %s: %v", addr, err)
	}

	return rdb
}

func resetShowState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, showID uuid.UUID, seatIDs ...uuid.UUID) {
	t.Helper()

	if _, err := pool.Exec(ctx, `DELETE FROM bookings WHERE show_id = $1`, showID); err != nil {
		t.Fatalf("reset bookings: %v", err)
	}
	if _, err := pool.Exec(
		ctx,
		`UPDATE show_seats SET status = 'available', held_by = NULL, held_until = NULL WHERE show_id = $1`,
		showID,
	); err != nil {
		t.Fatalf("reset show_seats: %v", err)
	}

	clearShowRedisKeys(ctx, rdb, showID, seatIDs...)
}

func clearShowRedisKeys(ctx context.Context, rdb *redis.Client, showID uuid.UUID, seatIDs ...uuid.UUID) {
	keys := make([]string, 0, len(seatIDs)+1)
	keys = append(keys, seatMapCacheKey(showID))
	for _, seatID := range seatIDs {
		keys = append(keys, fmt.Sprintf("seat:%s:%s", showID, seatID))
	}
	_ = rdb.Del(ctx, keys...).Err()
}

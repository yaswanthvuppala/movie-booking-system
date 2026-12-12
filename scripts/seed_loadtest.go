package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"movie-booking-system/internal/config"
	"movie-booking-system/internal/database"
	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/service"
)

const (
	customerCount = 500
	seatRows      = 6  // A..F
	seatsPerRow   = 10 // 1..10 => 60 seats total
)

type loadTestSeedOutput struct {
	ShowID  string   `json:"show_id"`
	SeatIDs []string `json:"seat_ids"`
	Tokens  []string `json:"tokens"`
}

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	pool, err := database.ConnectDB(cfg)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pwHashBytes, err := bcrypt.GenerateFromPassword([]byte("LoadTest@123"), bcrypt.MinCost)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}
	pwHash := string(pwHashBytes)

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	// 1. Upsert 500 test customer accounts in a single batch.
	userBatch := &pgx.Batch{}
	for i := 1; i <= customerCount; i++ {
		name := fmt.Sprintf("LoadTest Customer %03d", i)
		email := fmt.Sprintf("loadtest_customer_%03d@cinebook.local", i)
		userBatch.Queue(
			`INSERT INTO users (name, email, password_hash, role)
			 VALUES ($1, $2, $3, 'CUSTOMER')
			 ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name
			 RETURNING id`,
			name, email, pwHash,
		)
	}

	br := tx.SendBatch(ctx, userBatch)
	userIDs := make([]uuid.UUID, 0, customerCount)
	for i := 0; i < customerCount; i++ {
		var id uuid.UUID
		if err := br.QueryRow().Scan(&id); err != nil {
			_ = br.Close()
			log.Fatalf("upsert customer %d: %v", i+1, err)
		}
		userIDs = append(userIDs, id)
	}
	if err := br.Close(); err != nil {
		log.Fatalf("close user batch: %v", err)
	}

	// 2. Ensure partner, movie, active theatre, screen, and 60 seats exist.
	var partnerID uuid.UUID
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO users (name, email, password_hash, role)
		 VALUES ('LoadTest Partner', 'loadtest_partner@cinebook.local', $1, 'PARTNER')
		 ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id`,
		pwHash,
	).Scan(&partnerID); err != nil {
		log.Fatalf("upsert loadtest partner: %v", err)
	}

	var movieID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM movies WHERE title = 'LoadTest Release Spike' LIMIT 1`).Scan(&movieID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(
			ctx,
			`INSERT INTO movies (title, description, duration_minutes, language)
			 VALUES ('LoadTest Release Spike', 'Automated k6 concurrency and spike verification movie.', 135, 'English')
			 RETURNING id`,
		).Scan(&movieID)
	}
	if err != nil {
		log.Fatalf("ensure loadtest movie: %v", err)
	}

	var theatreID uuid.UUID
	err = tx.QueryRow(
		ctx,
		`SELECT id FROM theatres WHERE partner_id = $1 AND name = 'LoadTest IMAX Arena' LIMIT 1`,
		partnerID,
	).Scan(&theatreID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(
			ctx,
			`INSERT INTO theatres (partner_id, name, address, city, status)
			 VALUES ($1, 'LoadTest IMAX Arena', '100 Load Test Blvd', 'Bangalore', 'ACTIVE')
			 RETURNING id`,
			partnerID,
		).Scan(&theatreID)
	}
	if err != nil {
		log.Fatalf("ensure loadtest theatre: %v", err)
	}

	var screenID uuid.UUID
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO screens (theatre_id, screen_name)
		 VALUES ($1, 'LoadTest Screen 1')
		 ON CONFLICT (theatre_id, screen_name) DO UPDATE SET screen_name = EXCLUDED.screen_name
		 RETURNING id`,
		theatreID,
	).Scan(&screenID); err != nil {
		log.Fatalf("ensure loadtest screen: %v", err)
	}

	type seatSeed struct {
		id       uuid.UUID
		seatType string
		price    float64
	}
	seats := make([]seatSeed, 0, seatRows*seatsPerRow)
	for r := 0; r < seatRows; r++ {
		rowLabel := string(rune('A' + r))
		seatType := "regular"
		price := 200.0
		if r >= 2 && r <= 3 {
			seatType = "premium"
			price = 350.0
		} else if r >= 4 {
			seatType = "recliner"
			price = 500.0
		}

		for num := 1; num <= seatsPerRow; num++ {
			var seatID uuid.UUID
			if err := tx.QueryRow(
				ctx,
				`INSERT INTO seats (screen_id, row_label, seat_number, seat_type)
				 VALUES ($1, $2, $3, $4)
				 ON CONFLICT (screen_id, row_label, seat_number)
				 DO UPDATE SET seat_type = EXCLUDED.seat_type
				 RETURNING id`,
				screenID, rowLabel, num, seatType,
			).Scan(&seatID); err != nil {
				log.Fatalf("ensure seat %s%d: %v", rowLabel, num, err)
			}
			seats = append(seats, seatSeed{id: seatID, seatType: seatType, price: price})
		}
	}

	// 3. Create a fresh future show after any existing shows on this screen so every run starts with 60 available seats.
	var startTime time.Time
	if err := tx.QueryRow(
		ctx,
		`SELECT GREATEST(now() + interval '24 hours', COALESCE(MAX(end_time), now()) + interval '1 hour')
		 FROM shows WHERE screen_id = $1`,
		screenID,
	).Scan(&startTime); err != nil {
		log.Fatalf("compute show start time: %v", err)
	}
	endTime := startTime.Add(135 * time.Minute)

	var showID uuid.UUID
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO shows (movie_id, screen_id, start_time, end_time)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id`,
		movieID, screenID, startTime, endTime,
	).Scan(&showID); err != nil {
		log.Fatalf("create loadtest show: %v", err)
	}

	seatBatch := &pgx.Batch{}
	seatIDs := make([]string, 0, len(seats))
	for _, s := range seats {
		seatIDs = append(seatIDs, s.id.String())
		seatBatch.Queue(
			`INSERT INTO show_seats (show_id, screen_id, seat_id, status, price)
			 VALUES ($1, $2, $3, 'available', $4)`,
			showID, screenID, s.id, s.price,
		)
	}
	sbr := tx.SendBatch(ctx, seatBatch)
	for i := 0; i < len(seats); i++ {
		if _, err := sbr.Exec(); err != nil {
			_ = sbr.Close()
			log.Fatalf("insert show_seat %d: %v", i, err)
		}
	}
	if err := sbr.Close(); err != nil {
		log.Fatalf("close show_seat batch: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("commit seed tx: %v", err)
	}

	// 4. Mint 500 HS256 JWT tokens matching service.AuthClaims.
	now := time.Now().UTC()
	tokens := make([]string, 0, len(userIDs))
	secret := []byte(cfg.JWTSecret)
	for _, uid := range userIDs {
		claims := service.AuthClaims{
			UserID: uid,
			Role:   domain.RoleCustomer,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   uid.String(),
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		signed, err := tok.SignedString(secret)
		if err != nil {
			log.Fatalf("sign jwt for user %s: %v", uid, err)
		}
		tokens = append(tokens, signed)
	}

	outPath := filepath.Join("loadtest", "tokens.json")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		log.Fatalf("create loadtest dir: %v", err)
	}
	encoded, err := json.MarshalIndent(loadTestSeedOutput{
		ShowID:  showID.String(),
		SeatIDs: seatIDs,
		Tokens:  tokens,
	}, "", "  ")
	if err != nil {
		log.Fatalf("marshal tokens.json: %v", err)
	}
	if err := os.WriteFile(outPath, encoded, 0o600); err != nil {
		log.Fatalf("write %s: %v", outPath, err)
	}

	fmt.Printf("Seeded %d customer accounts, 1 show (%s) with %d available seats -> %s\n",
		len(tokens), showID, len(seatIDs), outPath)
}

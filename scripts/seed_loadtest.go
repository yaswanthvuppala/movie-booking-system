package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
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

type loadTestSeedOutput struct {
	ShowID  string   `json:"show_id"`
	SeatIDs []string `json:"seat_ids"`
	Tokens  []string `json:"tokens"`
}

type seatSeed struct {
	id    uuid.UUID
	price float64
}

func main() {
	usersCount := flag.Int("users", 10000, "number of test customer accounts to seed")
	rowsCount := flag.Int("rows", 12, "number of seat rows")
	colsCount := flag.Int("cols", 10, "number of seats per row")
	flag.Parse()

	if *usersCount <= 0 {
		log.Fatalf("-users must be > 0")
	}
	if *rowsCount <= 0 || *colsCount <= 0 {
		log.Fatalf("-rows and -cols must be > 0")
	}

	startedAt := time.Now()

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

	// 1. Bulk-copy test customer accounts via pgx.CopyFrom into a temp table, then upsert into users.
	if _, err := tx.Exec(ctx, `
		CREATE TEMP TABLE tmp_loadtest_users (
			id UUID NOT NULL,
			name VARCHAR(200) NOT NULL,
			email VARCHAR(255) NOT NULL,
			password_hash TEXT NOT NULL,
			role VARCHAR(20) NOT NULL
		) ON COMMIT DROP`); err != nil {
		log.Fatalf("create temp users table: %v", err)
	}

	userRows := make([][]any, *usersCount)
	for i := 0; i < *usersCount; i++ {
		userRows[i] = []any{
			uuid.New(),
			fmt.Sprintf("LoadTest Customer %05d", i+1),
			fmt.Sprintf("loadtest_customer_%05d@cinebook.local", i+1),
			pwHash,
			string(domain.RoleCustomer),
		}
	}

	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"tmp_loadtest_users"},
		[]string{"id", "name", "email", "password_hash", "role"},
		pgx.CopyFromRows(userRows),
	); err != nil {
		log.Fatalf("copy temp users: %v", err)
	}

	userQueryRows, err := tx.Query(ctx, `
		INSERT INTO users (id, name, email, password_hash, role)
		SELECT id, name, email, password_hash, role
		FROM tmp_loadtest_users
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`)
	if err != nil {
		log.Fatalf("upsert loadtest users: %v", err)
	}

	userIDs := make([]uuid.UUID, 0, *usersCount)
	for userQueryRows.Next() {
		var id uuid.UUID
		if err := userQueryRows.Scan(&id); err != nil {
			userQueryRows.Close()
			log.Fatalf("scan user id: %v", err)
		}
		userIDs = append(userIDs, id)
	}
	if err := userQueryRows.Err(); err != nil {
		userQueryRows.Close()
		log.Fatalf("iterate user rows: %v", err)
	}
	userQueryRows.Close()

	// 2. Ensure partner, movie, active theatre, and screen exist.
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

	// 3. Bulk-copy screen seats into a temp table, upsert into seats, then populate show_seats via pgx.CopyFrom.
	if _, err := tx.Exec(ctx, `
		CREATE TEMP TABLE tmp_loadtest_seats (
			screen_id UUID NOT NULL,
			row_label VARCHAR(10) NOT NULL,
			seat_number INT NOT NULL,
			seat_type VARCHAR(30) NOT NULL,
			price NUMERIC(10,2) NOT NULL
		) ON COMMIT DROP`); err != nil {
		log.Fatalf("create temp seats table: %v", err)
	}

	totalSeats := (*rowsCount) * (*colsCount)
	seatRowsData := make([][]any, 0, totalSeats)
	priceByCoord := make(map[string]float64, totalSeats)
	for r := 0; r < *rowsCount; r++ {
		lbl := rowLabelForIndex(r)
		seatType, price := seatClassForRow(r, *rowsCount)
		for c := 1; c <= *colsCount; c++ {
			seatRowsData = append(seatRowsData, []any{screenID, lbl, c, seatType, price})
			priceByCoord[fmt.Sprintf("%s:%d", lbl, c)] = price
		}
	}

	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"tmp_loadtest_seats"},
		[]string{"screen_id", "row_label", "seat_number", "seat_type", "price"},
		pgx.CopyFromRows(seatRowsData),
	); err != nil {
		log.Fatalf("copy temp seats: %v", err)
	}

	seatQueryRows, err := tx.Query(ctx, `
		INSERT INTO seats (screen_id, row_label, seat_number, seat_type)
		SELECT screen_id, row_label, seat_number, seat_type
		FROM tmp_loadtest_seats
		ON CONFLICT (screen_id, row_label, seat_number)
		DO UPDATE SET seat_type = EXCLUDED.seat_type
		RETURNING id, row_label, seat_number`)
	if err != nil {
		log.Fatalf("upsert screen seats: %v", err)
	}

	seats := make([]seatSeed, 0, totalSeats)
	for seatQueryRows.Next() {
		var id uuid.UUID
		var lbl string
		var num int
		if err := seatQueryRows.Scan(&id, &lbl, &num); err != nil {
			seatQueryRows.Close()
			log.Fatalf("scan seat id: %v", err)
		}
		seats = append(seats, seatSeed{
			id:    id,
			price: priceByCoord[fmt.Sprintf("%s:%d", lbl, num)],
		})
	}
	if err := seatQueryRows.Err(); err != nil {
		seatQueryRows.Close()
		log.Fatalf("iterate seat rows: %v", err)
	}
	seatQueryRows.Close()

	// 4. Create a fresh future show after any existing shows on this screen.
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

	showSeatRows := make([][]any, len(seats))
	seatIDs := make([]string, len(seats))
	for i, s := range seats {
		seatIDs[i] = s.id.String()
		showSeatRows[i] = []any{showID, screenID, s.id, "available", s.price}
	}

	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"show_seats"},
		[]string{"show_id", "screen_id", "seat_id", "status", "price"},
		pgx.CopyFromRows(showSeatRows),
	); err != nil {
		log.Fatalf("copy show_seats: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("commit seed tx: %v", err)
	}

	// 5. Mint HS256 JWT tokens matching service.AuthClaims.
	now := time.Now().UTC()
	issuedAt := jwt.NewNumericDate(now)
	expiresAt := jwt.NewNumericDate(now.Add(24 * time.Hour))
	secret := []byte(cfg.JWTSecret)
	tokens := make([]string, len(userIDs))

	for i, uid := range userIDs {
		claims := service.AuthClaims{
			UserID: uid,
			Role:   domain.RoleCustomer,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   uid.String(),
				IssuedAt:  issuedAt,
				ExpiresAt: expiresAt,
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		signed, err := tok.SignedString(secret)
		if err != nil {
			log.Fatalf("sign jwt for user %s: %v", uid, err)
		}
		tokens[i] = signed
	}

	outPath := filepath.Join("loadtest", "tokens.json")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		log.Fatalf("create loadtest dir: %v", err)
	}
	encoded, err := json.Marshal(loadTestSeedOutput{
		ShowID:  showID.String(),
		SeatIDs: seatIDs,
		Tokens:  tokens,
	})
	if err != nil {
		log.Fatalf("marshal tokens.json: %v", err)
	}
	if err := os.WriteFile(outPath, encoded, 0o600); err != nil {
		log.Fatalf("write %s: %v", outPath, err)
	}

	fmt.Printf("Seeded %d customer accounts, 1 show (%s) with %d available seats (%dx%d) in %s -> %s\n",
		len(tokens), showID, len(seatIDs), *rowsCount, *colsCount, time.Since(startedAt).Round(time.Millisecond), outPath)
}

func rowLabelForIndex(idx int) string {
	if idx < 26 {
		return string(rune('A' + idx))
	}
	first := idx/26 - 1
	second := idx % 26
	return string(rune('A'+first)) + string(rune('A'+second))
}

func seatClassForRow(rowIdx, totalRows int) (string, float64) {
	third := totalRows / 3
	if third < 1 {
		third = 1
	}
	if rowIdx < third {
		return "regular", 200.0
	}
	if rowIdx < third*2 {
		return "premium", 350.0
	}
	return "recliner", 500.0
}

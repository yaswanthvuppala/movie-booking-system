# CineBook — Movie Ticket Booking System

A concurrency-safe **Movie Ticket Booking System** built with **Go (`net/http` + `pgx/v5` + `go-redis/v9`)**, **PostgreSQL 16**, **Redis 7**, and a **React + Vite + Tailwind CSS** frontend.

---

## Key Features

- **Role-Based Access Control (RBAC)** with JWT authentication & bcrypt password hashing:
  - `CUSTOMER`: Browse cities/movies/showtimes/seats, manage profile, hold seats for 5 minutes, confirm or cancel bookings.
  - `PARTNER`: Register theatres, configure screens & seat layouts (`regular`, `premium`, `recliner`), and schedule shows (enforces `partner_id == currentUserID`, theatre `status == 'ACTIVE'`, and non-overlapping screen showtimes).
  - `PLATFORM_ADMIN`: Manage cities and global movie catalog, upload movie posters, and approve or suspend partner theatres (`PENDING_APPROVAL`, `ACTIVE`, `SUSPENDED`).
- **Two-Layer Concurrency-Safe Seat Reservations (Redis + PostgreSQL)**:
  - **Distributed Redis Seat Locks** (`internal/lock/redis_lock.go`): `RedisSeatLockProvider` implements `domain.SeatLockProvider` using atomic Redis Lua scripts (`lockAllScript`, `holdsAllScript`, `unlockAllScript`) on `seat:<showID>:<seatID>` keys with a 5-minute TTL (`5 * time.Minute`), preventing partial multi-seat holds and rejecting contenders before hitting PostgreSQL.
  - **Compensating Rollback & Fallback**: In `BookingService.HoldSeats`, if PostgreSQL returns an error after a Redis lock is acquired, `UnlockAll` releases the temporary Redis lock. If Redis is unavailable, `BookingService` logs a warning and falls back directly to PostgreSQL.
  - **Authoritative PostgreSQL Guard**: `BookingRepo.HoldSeats` runs an atomic `UPDATE show_seats ... WHERE (status = 'available' OR (status = 'held' AND held_until < now()))` inside `pgx.Tx`, and `ConfirmBooking` uses `SELECT ... FOR UPDATE` + `SAVEPOINT` (returning `409 Conflict` on expired holds). Even if Redis keys are flushed (`FLUSHDB`) mid-hold, PostgreSQL prevents double bookings.
  - **Post-Commit Cleanup**: After `HoldSeats`, `ConfirmBooking`, and `CancelBooking` commit in PostgreSQL, `BookingService` releases the Redis locks (`UnlockAll` on confirm/cancel) and deletes `seatmap:<showID>` from Redis.
- **Redis Cache-Aside Seat Map Caching**:
  - `ShowService.GetSeatMap` caches show seat maps under `seatmap:<showID>` in Redis (`redis:7-alpine`) with a `2 * time.Second` TTL.
  - If Redis is unavailable or returns an error on `Get`/`Set`, the backend logs a warning and gracefully falls back to PostgreSQL so browsing never breaks.
- **Terminal Request & Redis Logging**:
  - `middleware.RequestLogger` logs every HTTP request (`HTTP <METHOD> <URI> -> <STATUS> (<DURATION>)`), alongside startup DB/Redis connection status and Redis cache/lock events.
- **Movie Posters**:
  - Supports external `poster_url` values on creation or local multipart uploads (`POST /api/v1/admin/movies/{id}/poster`, JPEG/PNG/WebP up to 10 MB) served from `GET /uploads/`.
- **Modern Dark-Mode Frontend (`frontend/`)**:
  - Built with React, Vite, Tailwind CSS, and React Router, proxying `/api`, `/health`, and `/uploads` to the Go backend.

---

## Project Structure

```text
movie-booking-system/
├── cmd/api/main.go                         # Server entrypoint, /api/v1 routes, graceful shutdown
├── internal/
│   ├── config/config.go                    # Environment configuration loader (.env)
│   ├── database/
│   │   ├── db.go                           # pgxpool PostgreSQL connection setup
│   │   └── redis.go                        # go-redis/v9 client setup & Ping health check
│   ├── domain/                             # Entities, request validation, errors, interfaces
│   │   ├── booking.go
│   │   ├── catalogue.go
│   │   ├── catalogue_test.go
│   │   ├── lock.go                         # SeatLockProvider interface (LockAll, HoldsAll, UnlockAll)
│   │   ├── role.go                         # RoleCustomer, RolePartner, RolePlatformAdmin
│   │   └── user.go
│   ├── lock/
│   │   ├── redis_lock.go                   # RedisSeatLockProvider with atomic Lua scripts
│   │   └── redis_lock_test.go              # Contention (1,000 goroutines), rollback, TTL, unlock tests
│   ├── repository/                         # PostgreSQL queries & transactions (pgx/v5)
│   │   ├── booking_repo.go
│   │   ├── catalogue_repo.go
│   │   ├── show_overlap_test.go
│   │   └── user_repo.go
│   ├── service/                            # Business logic, JWT/bcrypt, Redis cache & locks
│   │   ├── auth_service.go
│   │   ├── auth_service_test.go
│   │   ├── booking_service.go              # Redis locking + compensation + PostgreSQL fallback
│   │   ├── booking_service_test.go
│   │   ├── booking_concurrency_test.go     # 1,000-goroutine stampede & FLUSHDB guard tests
│   │   ├── partner_service.go
│   │   ├── show_service.go                 # Cache-Aside seat map caching (seatmap:<showID>, 2s TTL)
│   │   └── show_service_test.go
│   ├── handler/                            # HTTP JSON & multipart handlers
│   └── middleware/
│       ├── auth.go                         # JWT auth & RequireRoles RBAC middleware
│       ├── logger.go                       # RequestLogger HTTP method/URI/status/duration middleware
│       └── logger_test.go
├── migrations/
│   ├── schema.sql                          # Consolidated complete PostgreSQL schema (all 11 tables)
│   ├── 001_init_schema.sql                 # movies, theatres, screens, seats, shows, show_seats
│   ├── 002_users_and_bookings.sql          # users, bookings, payments, show_seats.held_by
│   ├── 003_booking_seats.sql               # bookings.seat_count & booking_seats
│   ├── 003_partner_rbac.sql                # Uppercase RBAC roles & theatre partner ownership
│   ├── 004_movie_poster_url.sql            # movies.poster_url column
│   ├── 004_payments_and_outbox.sql         # payments gateway_ref/status & outbox_events
│   └── 005_cities_and_theatre_pending.sql  # cities table & theatre default PENDING_APPROVAL
├── uploads/posters/                        # Uploaded movie poster images served at /uploads/
├── docs/openapi.json                       # OpenAPI 3.0 specification
├── frontend/                               # React + Vite + Tailwind CSS + React Router UI
├── loadtest/release_day_spike.js           # Grafana k6 release-day spike test
├── scripts/
│   ├── seed_loadtest.go                    # 10k-user / 120-seat PostgreSQL seeder (pgx.CopyFrom)
│   └── run.ps1                             # Windows PowerShell shortcut runner
├── Dockerfile                              # Multi-stage Go 1.26 -> Alpine 3.20 static binary build
├── Makefile                                # POSIX/WSL shortcuts (up, migrate, test-race, loadtest-10k)
├── docker-compose.yaml                     # PostgreSQL 16 (5433), Redis 7 (6380), and Go API (8080)
└── .env                                    # Local environment variables
```

---

## Prerequisites

- **Go** `1.26+`
- **Node.js** `18+` & **npm**
- **Docker** (for PostgreSQL 16 and Redis 7)

---

## Getting Started

### Option A: One-Command Full Backend Stack (`docker compose up --build`)
Start **PostgreSQL 16**, **Redis 7**, and the **Go API (`:8080`)** together with healthcheck gating, `./uploads` persistence, fresh-volume auto-schema initialization (`migrations/schema.sql`), and `net.core.somaxconn=4096`:
```powershell
docker compose up --build
```
Or run detached with shortcuts:
- **POSIX / WSL / Git Bash (`Makefile`)**: `make up`, `make migrate`, `make test-race`, `make loadtest-10k`
- **Windows PowerShell (`scripts/run.ps1`)**:
  ```powershell
  .\scripts\run.ps1 up
  .\scripts\run.ps1 migrate
  .\scripts\run.ps1 test-race
  .\scripts\run.ps1 loadtest-10k
  ```
Verify the containerized API is healthy at **http://localhost:8080/health** (`{"redis":"ok","status":"ok"}`).

### Option B: Run Dependencies in Docker & Go API Locally (Windows PowerShell)

1. Start PostgreSQL and Redis:
   ```powershell
   docker compose up -d postgres redis
   ```
   *(Docker maps PostgreSQL `5432` to host port `5433` and Redis `6379` to host port `6380`, matching `docker-compose.yaml` and `.env`.)*

2. Apply SQL Schema (on an existing/uninitialized DB):
   ```powershell
   Get-Content migrations/schema.sql | docker exec -i movie_postgres psql -U booking_user -d booking_db
   ```

3. Start the Go API Server (`:8080`):
   ```powershell
   go run ./cmd/api
   ```

### Start the Frontend (`:5173`)
In a separate terminal:
```powershell
cd frontend
npm install
npm run dev
```
Open **http://localhost:5173** in your browser.

---

## Promoting Users to `PLATFORM_ADMIN`

New registrations via `POST /api/v1/auth/register` support `CUSTOMER` (default) or `PARTNER`. To test Platform Admin flows, promote a user's role in PostgreSQL and log in again:

```powershell
# Promote to PLATFORM_ADMIN
docker exec -it movie_postgres psql -U booking_user -d booking_db -c "UPDATE users SET role = 'PLATFORM_ADMIN' WHERE email = 'admin@example.com';"
```

---

## API Endpoints

### Public
| Method | Path | Description |
|---|---|---|
| `GET` | `/health` | PostgreSQL connectivity check and Redis availability status |
| `POST` | `/api/v1/auth/register` | Register a new `CUSTOMER` or `PARTNER` account |
| `POST` | `/api/v1/auth/login` | Authenticate and receive JWT |
| `GET` | `/api/v1/cities` | List supported cities |
| `GET` | `/api/v1/movies` | List movies (optional `?city=`) |
| `GET` | `/api/v1/movies/{id}/shows` | List shows for a movie (optional `?city=`) |
| `GET` | `/api/v1/shows/{id}/seats` | List ordered seats via 2s Redis Cache-Aside with PostgreSQL fallback |
| `GET` | `/uploads/...` | Serve uploaded movie poster images |

### Authenticated Profile (All Roles)
| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/profile` | Get authenticated user's profile |
| `PATCH` | `/api/v1/profile` | Update authenticated user's profile |

### Customer (`CUSTOMER`)
| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/bookings` | List authenticated customer's bookings |
| `POST` | `/api/v1/bookings` | Atomically lock & hold seats for 5 minutes (`PENDING`) |
| `GET` | `/api/v1/bookings/{id}` | Get booking details & hold expiration |
| `POST` | `/api/v1/bookings/{id}/confirm` | Confirm booking (`CONFIRMED` or `409` if expired) & release Redis lock |
| `DELETE` | `/api/v1/bookings/{id}` | Cancel booking, release seats, and unlock Redis keys |

### Partner (`PARTNER`)
| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/partner/theatres` | List theatres (and screens) owned by the partner |
| `POST` | `/api/v1/partner/theatres` | Register a new theatre (`PENDING_APPROVAL`) |
| `POST` | `/api/v1/partner/screens` | Add a screen & seats to an owned `ACTIVE` theatre |
| `POST` | `/api/v1/partner/shows` | Schedule a non-overlapping show on an owned `ACTIVE` theatre and initialize `show_seats` |

### Platform Admin (`PLATFORM_ADMIN`)
| Method | Path | Description |
|---|---|---|
| `POST` | `/api/v1/admin/cities` | Add a new city |
| `POST` | `/api/v1/admin/movies` | Add a movie to the global catalog (optional `poster_url`) |
| `POST` | `/api/v1/admin/movies/{id}/poster` | Upload movie poster image (`poster` field: JPEG/PNG/WebP, max 10 MB) |
| `GET` | `/api/v1/admin/theatres` | List all partner theatres |
| `PATCH` | `/api/v1/admin/theatres/{id}/status` | Update theatre status (`PENDING_APPROVAL`, `ACTIVE`, `SUSPENDED`) |

---

## Running Tests

Run fast unit tests without requiring external services:
```powershell
go test -short ./...
```

Run distributed Redis seat-lock unit & integration tests (requires `movie_redis` running):
```powershell
go test -count=1 -v ./internal/lock/...
```

Run the full PostgreSQL + Redis concurrency & booking integration tests (1,000-goroutine stampede, all-or-nothing group hold, hold expiry, and Redis `FLUSHDB` mid-hold guard):
```powershell
go test -count=1 -v ./internal/service -run TestBookingConcurrency
```

Build the frontend for production:
```powershell
cd frontend
npm run build
```

---

## Load Testing (Grafana k6 Release-Day Spike)

Simulates a release-day ticket spike using [scripts/seed_loadtest.go](scripts/seed_loadtest.go) (`-users`, `-rows`, `-cols` flags with `pgx.CopyFrom` bulk copy) and [loadtest/release_day_spike.js](loadtest/release_day_spike.js) with two concurrent scenarios:
- **`browse`**: `ramping-vus` (`0 → 200` over `3s`, hold `200` for `25s`, ramp down `2s`) polling `GET /api/v1/shows/{id}/seats` (threshold: `p(95) < 50ms`), backed by `singleflight` cache-miss coalescing, raw JSON cache pass-through, and level-gated `slog` logging (`LOG_LEVEL=WARN`).
- **`book_spike`**: `shared-iterations` (`iterations = tokens.length`, `BOOK_VUS` default `300`, `maxDuration = 60s`) where each unique customer JWT executes 1 booking attempt via `POST /api/v1/bookings` (asserting strictly `201` or `409` with `0%` 5xx errors).

### How to Run (10,000 Users / 120 Seats)
1. Seed 10,000 customer JWTs (`loadtest/tokens.json`) and a fresh 120-seat (`12 × 10`) show:
   ```powershell
   go run ./scripts/seed_loadtest.go -users 10000 -rows 12 -cols 10
   ```
2. Start the API with raised rate limits, `DB_MAX_CONNS=20`, and `LOG_LEVEL=WARN`:
   ```powershell
   $env:RATE_LIMIT_BOOKINGS="100000"
   $env:RATE_LIMIT_SHOWS_SEATS="200000"
   $env:DB_MAX_CONNS="20"
   $env:LOG_LEVEL="WARN"
   go run ./cmd/api
   ```
3. Execute Grafana k6:
   ```powershell
   k6 run -e BOOK_VUS=300 loadtest/release_day_spike.js
   ```

### Benchmark Results (`k6 v2.4.0`, Windows Localhost)

#### Baseline (500 Users / 60 Seats, pre-`singleflight` / `slog` / raw JSON cache)
| Metric | `DB_MAX_CONNS=10` | `DB_MAX_CONNS=15` |
|---|---|---|
| Total `http_reqs` | `30,597` (`1,013.0/s`) | `43,956` (`1,459.5/s`) |
| `browse` latency (`avg` / `med` / `p95`) | `98.97ms` / `86.41ms` / `208.96ms` | `37.24ms` / `23.23ms` / `101.51ms` |
| `booking_created` (`201`) | `60` (exact 60-seat cap) | `60` (exact 60-seat cap) |
| `booking_conflict` (`409`) | `137` | `57` |
| `booking_5xx_rate` | `0.00%` (`0 / 500`) | `0.00%` (`0 / 500`) |
| TCP `connectex` refusals (`status=0`) | `303` (`book_spike`), `180` (`browse`) | `383` (`book_spike`), `171` (`browse`) |

#### Optimized (10,000 Users / 120 Seats, `singleflight` + `LOG_LEVEL=WARN` + raw JSON cache, `DB_MAX_CONNS=20`, `BOOK_VUS=300`)
| Metric | Result |
|---|---|
| Seed duration (`10,000` users + `120` seats + `10,000` JWTs) | `423ms` (`< 2s`) |
| Total `http_reqs` | `60,456` (`2,009.4/s`, `1.6 GB` received) |
| `browse` latency (`avg` / `med` / `p90` / `p95`) | `8.04ms` / `3.69ms` / `12.16ms` / **`24.7ms`** (`✓ p(95)<50ms`) |
| `booking_created` (`201`) | `120` (exact 120-seat cap) |
| `booking_conflict` (`409`) | `5,442` |
| `booking_5xx_rate` | `0.00%` (`0 / 10,000`) |
| TCP `connectex` refusals (`status=0`) | `4,438` (`book_spike`), `813` (`browse`) |

**Key Observations:**
- **Zero double-bookings & zero server errors**: Exactly `60` seats (baseline) and `120` seats (10k run) were booked with `0.00%` 5xx responses.
- **`singleflight` + `slog` (`LOG_LEVEL=WARN`) + raw JSON pass-through**: Cut `browse p(95)` from `208.96ms` (`MaxConns=10`) / `101.51ms` (`MaxConns=15`) down to **`24.7ms`** (passing `< 50ms`) at `2,009.4 req/s` even during a 10,000-request booking spike.
- **Windows localhost `SOMAXCONN=200`**: `browse` ramping (`0 → 200`) stabilized the browse pool, while `book_spike` launching `300` simultaneous VUs at `t=0` still exceeded Windows Desktop's `200`-slot kernel SYN accept queue during the initial 2.1s burst (`status=0` `connectex` refusals).

# CineBook — Movie Ticket Booking System

A concurrency-safe **Movie Ticket Booking System** built with **Go (`net/http` + `pgx/v5` + `go-redis/v9`)**, **PostgreSQL 16**, **Redis 7**, and a **React 19 + Vite + Tailwind CSS** frontend. Features distributed seat locking, real-time SSE seat-map updates, Razorpay/Mock payments with HMAC-verified webhooks, background outbox & hold-expiry workers, sliding-window rate limiting, and password / Google Sign-In / Email OTP authentication.

---

## Key Features

- **Authentication & Role-Based Access Control (RBAC)** with JWT & bcrypt:
  - **Local Email & Password** (`POST /api/v1/auth/register`, `POST /api/v1/auth/login`).
  - **Google Sign-In** (`POST /api/v1/auth/google`): verifies Google ID tokens via `google.golang.org/api/idtoken` (`internal/service/google_verifier.go`), requires `email_verified`, tracks `google_sub`, and returns `409 Conflict` on account conflicts (`503` when `GOOGLE_CLIENT_ID` is unset).
  - **Passwordless Email OTP** (`POST /api/v1/auth/otp/send`, `POST /api/v1/auth/otp/verify`): 6-digit OTPs stored in Redis (`5m` TTL, `60s` resend cooldown, `3` requests / `15m` per email, `10` requests / `15m` per IP, max `5` verification attempts), signed with `OTP_SECRET` (must be distinct from `JWT_SECRET`). Delivered via **Resend** (`RESEND_API_KEY` + `EMAIL_FROM`) or `LogEmailSender` fallback in local dev (`internal/notification/email_sender.go`).
  - **Roles**:
    - `CUSTOMER`: Browse cities/movies/showtimes/seats, manage profile, hold seats for 5 minutes, pay/confirm or cancel bookings.
    - `PARTNER`: Register theatres, configure screens & seat layouts (`regular`, `premium`, `recliner`), and schedule shows (enforces `partner_id == currentUserID`, theatre `status == 'ACTIVE'`, and non-overlapping screen showtimes).
    - `PLATFORM_ADMIN`: Manage cities and global movie catalog, upload movie posters, and approve or suspend partner theatres (`PENDING_APPROVAL`, `ACTIVE`, `SUSPENDED`).
- **Two-Layer Concurrency-Safe Seat Reservations (Redis + PostgreSQL)**:
  - **Distributed Redis Seat Locks** (`internal/lock/redis_lock.go`): `RedisSeatLockProvider` implements `domain.SeatLockProvider` using atomic Redis Lua scripts (`lockAllScript`, `holdsAllScript`, `unlockAllScript`) on `seat:<showID>:<seatID>` keys with a `5 * time.Minute` TTL, preventing partial multi-seat holds and rejecting contenders before hitting PostgreSQL.
  - **Compensating Rollback & Fallback**: In `BookingService.HoldSeats`, if PostgreSQL returns an error after a Redis lock is acquired, `UnlockAll` releases the temporary lock. If Redis is unavailable, `BookingService` logs a warning and falls back directly to PostgreSQL.
  - **Authoritative PostgreSQL Guard**: `BookingRepo.HoldSeats` runs an atomic `UPDATE show_seats ... WHERE (status = 'available' OR (status = 'held' AND held_until < now()))` inside `pgx.Tx`, and `ConfirmBooking` uses `SELECT ... FOR UPDATE` + `SAVEPOINT` (returning `409 Conflict` on expired holds). Even if Redis keys are flushed (`FLUSHDB`) mid-hold, PostgreSQL prevents double bookings.
  - **Post-Commit Cleanup**: After `HoldSeats`, `ConfirmBooking`, and `CancelBooking` commit, `BookingService` releases Redis locks (on confirm/cancel), invalidates `seatmap:<showID>`, and broadcasts a real-time seat update event.
- **Real-Time Seat-Map Updates (SSE + Redis Pub/Sub)**:
  - **SSE Endpoint** (`GET /api/v1/shows/{id}/seats/stream`, `internal/handler/show_handler.go`): subscribes to Redis Pub/Sub channel `seat-updates:<showID>`, waits for subscribe acknowledgment before emitting `event: connected`, clears the server write deadline via `http.NewResponseController(w).SetWriteDeadline(time.Time{})`, flushes every `event: seat_update` and `25s` `: heartbeat` comment immediately, and cleanly unsubscribes/closes on `<-r.Context().Done()` without leaking goroutines.
  - **Resilient Event Publisher** (`internal/service/seat_events.go`): shared `RedisSeatEventPublisher` publishes `SeatUpdateEvent` JSON on a detached `2s` timeout context with bounded retry (`2` attempts, `100ms` backoff) across:
    - `BookingService`: `HoldSeats` (`held`), `ConfirmBooking` (`booked`), `CancelBooking` (`available`).
    - `PaymentService`: webhook commits (`booked` on confirmation, `available` for released seats on failed payments).
    - `HoldExpirySweeper`: expired holds (`available`).
  - **React `EventSource` Client** (`frontend/src/pages/SeatSelectionPage.jsx`): fetches the initial snapshot via `GET /api/v1/shows/{id}/seats`, opens `EventSource` to patch individual seats and prune conflicting `selectedIds` in place, silently re-syncs on `onopen` after an `onerror` drop, closes cleanly on unmount, and runs a client-side `held_until` expiry sweep timer (`+100ms`).
- **Payments & HMAC-Verified Webhooks (`internal/service/payment_service.go`, `internal/payment/`)**:
  - **Idempotent Charge Initiation** (`POST /api/v1/bookings/{id}/payment`): requires `Idempotency-Key` header so retries never double-charge.
  - **Razorpay Standard Checkout & Mock Fallback**: uses `RazorpayGateway` when `RAZORPAY_KEY_ID` is set; otherwise falls back to `MockPaymentGateway`. Browser callbacks are verified at `POST /api/v1/payments/verify` without mutating booking state (webhooks remain the authoritative source of truth).
  - **HMAC-SHA256 Webhooks** (`POST /api/v1/webhooks/payment`, `POST /api/v1/webhooks/razorpay`): handle `payment.captured`, `order.paid`, and `payment.failed` idempotently, releasing seats/locks, invalidating cache, publishing SSE updates, and triggering refunds (via outbox or async fallback) if a seat hold expired mid-payment.
- **Background Workers (`internal/worker/`)**:
  - **`HoldExpirySweeper`** (`hold_expiry_sweeper.go`): runs every `5s` in PostgreSQL to flip expired holds (`status = 'held' AND held_until <= now()`) back to `available`, deletes `seatmap:<showID>`, and publishes `"available"` SSE events from the authoritative server clock.
  - **`OutboxRelay`** (`outbox_relay.go`): fixed 4-worker pool polling `outbox_events` every `500ms` (`FOR UPDATE SKIP LOCKED`, batch `50`, max `5` attempts before `DEAD_LETTER`) processing `BookingConfirmed` (e-ticket notification) and `RefundRequested` (gateway refund) idempotently.
- **Redis Cache-Aside (`singleflight` + Raw JSON) & Sliding-Window Rate Limiting**:
  - `ShowService.GetSeatMap` / `GetSeatMapJSON` caches seat maps under `seatmap:<showID>` (`2 * time.Second` TTL) with `singleflight` miss coalescing, raw JSON pass-through, and graceful PostgreSQL fallback.
  - `middleware.RateLimit` (`internal/middleware/ratelimit.go`) enforces an atomic Redis Lua sliding window (failing open if Redis is unavailable). Keys by `ratelimit:<scope>:user:<userID>` when authenticated (e.g., `POST /api/v1/bookings`, default `5/min`) and falls back to `ratelimit:<scope>:ip:<ip>` on unauthenticated routes (e.g., `GET /api/v1/shows/{id}/seats`, default `60/min`).
- **Structured Logging (`slog`)**:
  - `middleware.RequestLogger` logs HTTP method, URI, status, and duration (with `Unwrap()` and `Flush()` support for SSE streaming), alongside level-gated `slog` logging (`LOG_LEVEL`).
- **Movie Posters**:
  - Supports external `poster_url` values on creation or local multipart uploads (`POST /api/v1/admin/movies/{id}/poster`, JPEG/PNG/WebP up to 10 MB) served from `GET /uploads/`.
- **Modern Dark-Mode Frontend (`frontend/`)**:
  - Built with React 19, Vite, Tailwind CSS, React Router, and `@react-oauth/google` (with `Cross-Origin-Opener-Policy: same-origin-allow-popups` in `vite.config.js` for Google OAuth popups), proxying `/api`, `/health`, and `/uploads` to the Go backend.

---

## Project Structure

```text
movie-booking-system/
├── cmd/api/main.go                         # Server entrypoint, /api/v1 routes, workers, graceful shutdown
├── internal/
│   ├── config/
│   │   ├── config.go                       # Environment configuration loader (.env)
│   │   └── config_test.go                  # Config validation tests (incl. distinct OTP_SECRET)
│   ├── database/
│   │   ├── db.go                           # pgxpool PostgreSQL connection setup
│   │   └── redis.go                        # go-redis/v9 client setup & Ping health check
│   ├── domain/                             # Entities, request validation, errors, interfaces
│   │   ├── booking.go
│   │   ├── catalogue.go
│   │   ├── catalogue_test.go
│   │   ├── lock.go                         # SeatLockProvider interface (LockAll, HoldsAll, UnlockAll)
│   │   ├── payment.go                      # Payment, outbox, Razorpay webhook & callback types
│   │   ├── role.go                         # RoleCustomer, RolePartner, RolePlatformAdmin
│   │   └── user.go                         # User & auth provider types
│   ├── lock/
│   │   ├── redis_lock.go                   # RedisSeatLockProvider with atomic Lua scripts
│   │   └── redis_lock_test.go              # Contention (1,000 goroutines), rollback, TTL, unlock tests
│   ├── notification/
│   │   ├── email_sender.go                 # ResendEmailSender (REST) & LogEmailSender (local dev)
│   │   └── email_sender_test.go
│   ├── payment/
│   │   ├── mock_gateway.go                 # Local mock payment & refund gateway
│   │   ├── razorpay_gateway.go             # Razorpay Orders, Refunds & HMAC signature verification
│   │   └── razorpay_gateway_test.go
│   ├── repository/                         # PostgreSQL queries & transactions (pgx/v5)
│   │   ├── booking_repo.go
│   │   ├── catalogue_repo.go
│   │   ├── payment_repo.go
│   │   ├── show_overlap_test.go
│   │   └── user_repo.go
│   ├── service/                            # Business logic, auth, payments, Redis cache/locks/PubSub
│   │   ├── auth_service.go                 # JWT/bcrypt, Google Sign-In, Email OTP + Redis scripts
│   │   ├── auth_service_test.go
│   │   ├── booking_service.go              # Redis locking + compensation + DB fallback + SSE events
│   │   ├── booking_service_test.go
│   │   ├── booking_concurrency_test.go     # 1,000-goroutine stampede & FLUSHDB guard tests
│   │   ├── google_verifier.go              # Google ID token verifier (google.golang.org/api/idtoken)
│   │   ├── partner_service.go
│   │   ├── payment_service.go              # Idempotent payments, webhooks, refunds, SSE events
│   │   ├── payment_service_test.go
│   │   ├── payment_webhook_test.go
│   │   ├── payment_integration_test.go
│   │   ├── seat_events.go                  # SeatUpdateEvent & resilient RedisSeatEventPublisher
│   │   ├── show_service.go                 # Cache-Aside seat map (seatmap:<showID>, 2s TTL, singleflight)
│   │   └── show_service_test.go
│   ├── handler/                            # HTTP JSON, multipart & SSE handlers
│   │   ├── admin_catalogue_handler.go
│   │   ├── auth_handler.go                 # Register, Login, GoogleLogin, SendOTP, VerifyOTP, Profile
│   │   ├── auth_handler_test.go
│   │   ├── booking_handler.go
│   │   ├── booking_handler_test.go
│   │   ├── browse_handler.go
│   │   ├── partner_handler.go
│   │   ├── payment_handler.go
│   │   ├── payment_handler_test.go
│   │   ├── show_handler.go                 # GET /api/v1/shows/{id}/seats/stream (SSE + heartbeat)
│   │   ├── show_handler_test.go            # SSE delivery, heartbeat & goroutine-leak tests
│   │   ├── webhook_handler.go
│   │   └── webhook_handler_test.go
│   ├── middleware/
│   │   ├── auth.go                         # JWT RequireAuth & RequireRoles RBAC middleware
│   │   ├── logger.go                       # RequestLogger with Unwrap() & Flush() for SSE
│   │   ├── logger_test.go
│   │   ├── ratelimit.go                    # Redis Lua sliding-window rate limiter (fail-open)
│   │   └── ratelimit_test.go
│   └── worker/
│       ├── hold_expiry_sweeper.go          # Releases expired holds every 5s & broadcasts SSE updates
│       ├── hold_expiry_sweeper_test.go
│       ├── outbox_relay.go                 # 4-worker outbox poller (500ms, SKIP LOCKED)
│       └── outbox_relay_test.go
├── migrations/
│   ├── schema.sql                          # Consolidated PostgreSQL schema (all 11 tables, incl. 006)
│   ├── 001_init_schema.sql                 # movies, theatres, screens, seats, shows, show_seats
│   ├── 002_users_and_bookings.sql          # users, bookings, payments, show_seats.held_by
│   ├── 003_booking_seats.sql               # bookings.seat_count & booking_seats
│   ├── 003_partner_rbac.sql                # Uppercase RBAC roles & theatre partner ownership
│   ├── 004_movie_poster_url.sql            # movies.poster_url column
│   ├── 004_payments_and_outbox.sql         # payments gateway_ref/status & outbox_events
│   ├── 005_cities_and_theatre_pending.sql  # cities table & theatre default PENDING_APPROVAL
│   └── 006_auth_providers_and_otp.sql      # users auth_provider, email_verified, google_sub, nullable password_hash
├── uploads/posters/                        # Uploaded movie poster images served at /uploads/
├── docs/openapi.json                       # OpenAPI 3.0 specification
├── frontend/                               # React 19 + Vite + Tailwind CSS + React Router UI
│   └── .env.example                        # Public frontend env vars (VITE_RAZORPAY_KEY_ID, VITE_GOOGLE_CLIENT_ID)
├── loadtest/release_day_spike.js           # Grafana k6 release-day spike test
├── scripts/
│   ├── seed_loadtest.go                    # 10k-user / 120-seat PostgreSQL seeder (pgx.CopyFrom)
│   └── run.ps1                             # Windows PowerShell shortcut runner
├── Dockerfile                              # Multi-stage Go 1.26 -> Alpine 3.20 static binary build
├── Makefile                                # POSIX/WSL shortcuts (up, migrate, test-race, loadtest-10k)
├── docker-compose.yaml                     # PostgreSQL 16 (5433), Redis 7 (6380), and Go API (8080)
├── .env.example                            # Backend environment variable template
└── .env                                    # Local environment variables (gitignored)
```

---

## Prerequisites

- **Go** `1.26+`
- **Node.js** `18+` & **npm**
- **Docker** (for PostgreSQL 16 and Redis 7)

---

## Environment Configuration

Copy the templates before starting locally:
```powershell
Copy-Item .env.example .env
Copy-Item frontend\.env.example frontend\.env
```

### Backend (`.env`)
| Variable | Required | Default / Notes |
|---|---|---|
| `APP_PORT` | Yes | `8080` |
| `LOG_LEVEL` | No | `INFO` (`DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` | Yes | Local Docker maps PostgreSQL to `127.0.0.1:5433` (`booking_user` / `booking_pass` / `booking_db` / `disable`) |
| `DB_MAX_CONNS` | No | `10` |
| `REDIS_ADDR` | Yes | `127.0.0.1:6380` (Docker internal: `redis:6379`) |
| `JWT_SECRET` | Yes | Signing key for JWTs |
| `OTP_SECRET` | Optional | Must be **distinct** from `JWT_SECRET` when set; required to enable Email OTP sign-in |
| `GOOGLE_CLIENT_ID` | Optional | Leave empty to disable `/api/v1/auth/google` (`503`) |
| `RESEND_API_KEY` | Optional | Leave empty to use `LogEmailSender` (prints OTP codes to server logs in local dev) |
| `EMAIL_FROM` | Optional | `CineBook <onboarding@resend.dev>` |
| `RATE_LIMIT_BOOKINGS` | No | `5` requests/minute (keyed by `userID`) |
| `RATE_LIMIT_SHOWS_SEATS` | No | `60` requests/minute (keyed by client IP) |
| `WEBHOOK_SECRET` | No | `dev-webhook-secret-change-in-production` |
| `RAZORPAY_KEY_ID`, `RAZORPAY_KEY_SECRET`, `RAZORPAY_WEBHOOK_SECRET` | Optional | Leave `RAZORPAY_KEY_ID` empty to use `MockPaymentGateway` |
| `ADMIN_NAME`, `ADMIN_EMAIL`, `ADMIN_PASSWORD` | No | Seeded platform admin (`Platform Admin` / `admin@cinebook.in` / `Admin@12345`) |

### Frontend (`frontend/.env`)
| Variable | Notes |
|---|---|
| `VITE_RAZORPAY_KEY_ID` | Public Razorpay Key ID for Checkout SDK. Never put `RAZORPAY_KEY_SECRET` or `RAZORPAY_WEBHOOK_SECRET` here. |
| `VITE_GOOGLE_CLIENT_ID` | Public Google OAuth Client ID (same value as backend `GOOGLE_CLIENT_ID`). |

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
   *(Docker maps PostgreSQL `5432` to host port `5433` and Redis `6379` to host port `6380`, matching `docker-compose.yaml` and `.env.example`.)*

2. Apply SQL Schema (on an existing/uninitialized DB):
   ```powershell
   Get-Content migrations/schema.sql | docker exec -i movie_postgres psql -U booking_user -d booking_db
   ```
   *(If upgrading an older database created before auth-provider/OTP support, apply [migrations/006_auth_providers_and_otp.sql](migrations/006_auth_providers_and_otp.sql).)*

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

New registrations via `POST /api/v1/auth/register` support `CUSTOMER` (default) or `PARTNER`. The API also seeds an admin account from `ADMIN_NAME` / `ADMIN_EMAIL` / `ADMIN_PASSWORD` on startup. To promote an existing user in PostgreSQL, run:

```powershell
docker exec -it movie_postgres psql -U booking_user -d booking_db -c "UPDATE users SET role = 'PLATFORM_ADMIN' WHERE email = 'admin@example.com';"
```

---

## API Endpoints

### Public
| Method | Path | Description |
|---|---|---|
| `GET` | `/health` | PostgreSQL connectivity check and Redis availability status |
| `POST` | `/api/v1/auth/register` | Register a new `CUSTOMER` or `PARTNER` account |
| `POST` | `/api/v1/auth/login` | Authenticate with email/password and receive JWT |
| `POST` | `/api/v1/auth/google` | Verify Google ID token and sign in / create `CUSTOMER` account |
| `POST` | `/api/v1/auth/otp/send` | Send a 6-digit login OTP (rate-limited by IP and email with `Retry-After`) |
| `POST` | `/api/v1/auth/otp/verify` | Verify 6-digit OTP and receive JWT |
| `GET` | `/api/v1/cities` | List supported cities |
| `GET` | `/api/v1/movies` | List movies (optional `?city=`) |
| `GET` | `/api/v1/movies/{id}/shows` | List shows for a movie (optional `?city=`) |
| `GET` | `/api/v1/shows/{id}/seats` | List ordered seats via 2s Redis Cache-Aside with `singleflight` (IP rate-limited) |
| `GET` | `/api/v1/shows/{id}/seats/stream` | Live seat-map updates via SSE (`event: connected`, `event: seat_update`, `25s` `: heartbeat`) |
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
| `POST` | `/api/v1/bookings` | Atomically lock & hold seats for 5 minutes (`PENDING`, user-ID rate-limited) |
| `GET` | `/api/v1/bookings/{id}` | Get booking details & hold expiration |
| `POST` | `/api/v1/bookings/{id}/confirm` | Confirm booking (`CONFIRMED` or `409` if expired), release lock & broadcast SSE update |
| `POST` | `/api/v1/bookings/{id}/payment` | Initiate idempotent payment charge (requires `Idempotency-Key` header) |
| `POST` | `/api/v1/payments/verify` | Verify Razorpay Checkout callback signature (non-mutating; webhook is authoritative) |
| `DELETE` | `/api/v1/bookings/{id}` | Cancel booking, release seats, unlock Redis keys & broadcast SSE update |

### Payment Webhooks (HMAC-SHA256 Authenticated)
| Method | Path | Description |
|---|---|---|
| `POST` | `/api/v1/webhooks/payment` | Process generic payment webhook (`SUCCEEDED` / `FAILED`) idempotently |
| `POST` | `/api/v1/webhooks/razorpay` | Process Razorpay `payment.captured`, `order.paid`, and `payment.failed` events |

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

Run SSE handler, booking event publishing, config, email, auth, payment, and worker tests with the race detector (requires `movie_redis` running for Redis integration tests):
```powershell
go test -race ./internal/handler ./internal/service ./internal/worker ./internal/middleware ./internal/config ./internal/notification ./internal/payment
```

Run distributed Redis seat-lock unit & integration tests (requires `movie_redis` running):
```powershell
go test -count=1 -v ./internal/lock/...
```

Run the full PostgreSQL + Redis concurrency & booking integration tests (1,000-goroutine stampede, all-or-nothing group hold, hold expiry, and Redis `FLUSHDB` mid-hold guard):
```powershell
go test -count=1 -v ./internal/service -run TestBookingConcurrency
```

Build the backend & frontend for production:
```powershell
go build ./cmd/api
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

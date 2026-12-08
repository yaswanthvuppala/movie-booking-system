# CineBook — Movie Ticket Booking System

A concurrency-safe **Movie Ticket Booking System** built with **Go (`net/http` + `pgx/v5`)**, **PostgreSQL 16**, and a **React + Vite + Tailwind CSS** frontend.

---

## Key Features

- **Role-Based Access Control (RBAC)** with JWT authentication & bcrypt password hashing:
  - `CUSTOMER`: Browse movies/showtimes/seats, hold seats for 5 minutes, confirm or cancel bookings.
  - `PARTNER`: Register theatres, configure screens & seat layouts (`regular`, `premium`, `recliner`), and schedule shows (enforces `partner_id == currentUserID` and theatre `status == 'ACTIVE'`).
  - `PLATFORM_ADMIN`: Manage global movie catalog and approve or suspend partner theatres (`PENDING_APPROVAL`, `ACTIVE`, `SUSPENDED`).
- **Concurrency-Safe Seat Reservations**:
  - Atomic PostgreSQL `UPDATE ... WHERE (status = 'available' OR (status = 'held' AND held_until < now()))` inside `pgx.Tx` transactions prevents double-booking under high concurrency.
  - Group seat holds are all-or-nothing.
  - `ConfirmBooking` uses `SELECT ... FOR UPDATE` and a `SAVEPOINT` to verify active holds, automatically marking expired holds as `EXPIRED` (`409 Conflict`).
- **Modern Dark-Mode Frontend (`frontend/`)**:
  - Built with React, Vite, Tailwind CSS, and React Router, proxying `/api` and `/health` to the Go backend.

---

## Project Structure

```text
movie-booking-system/
├── cmd/api/main.go                      # Server entrypoint, /api/v1 routes, graceful shutdown
├── internal/
│   ├── config/config.go                 # Environment configuration loader (.env)
│   ├── database/db.go                   # pgxpool connection setup
│   ├── domain/                          # Entities, request validation, errors, interfaces
│   │   ├── booking.go
│   │   ├── catalogue.go
│   │   ├── role.go                      # RoleCustomer, RolePartner, RolePlatformAdmin
│   │   └── user.go
│   ├── repository/                      # PostgreSQL queries & transactions (pgx/v5)
│   ├── service/                         # Business logic, JWT/bcrypt, concurrency tests
│   ├── handler/                         # HTTP JSON handlers
│   └── middleware/auth.go               # JWT auth & RequireRoles RBAC middleware
├── migrations/
│   ├── 001_init_schema.sql              # movies, theatres, screens, seats, shows, show_seats
│   ├── 002_users_and_bookings.sql       # users, bookings, payments, show_seats.held_by
│   ├── 003_booking_seats.sql            # bookings.seat_count & booking_seats
│   └── 003_partner_rbac.sql             # Uppercase RBAC roles & theatre partner ownership
├── docs/openapi.json                    # OpenAPI 3.0 specification
├── frontend/                            # React + Vite + Tailwind CSS + React Router UI
├── docker-compose.yaml                  # PostgreSQL 16 service (port 5433 -> 5432)
└── .env                                 # Local environment variables
```

---

## Prerequisites

- **Go** `1.23+`
- **Node.js** `18+` & **npm**
- **Docker** (for PostgreSQL 16)

---

## Getting Started (Windows PowerShell)

### 1. Start PostgreSQL
```powershell
docker compose up -d
```
*(Docker maps container port `5432` to host port `5433` as configured in `docker-compose.yaml` and `.env`.)*

### 2. Apply SQL Migrations (in order)
```powershell
Get-Content migrations/001_init_schema.sql | docker exec -i movie_postgres psql -U booking_user -d booking_db
Get-Content migrations/002_users_and_bookings.sql | docker exec -i movie_postgres psql -U booking_user -d booking_db
Get-Content migrations/003_booking_seats.sql | docker exec -i movie_postgres psql -U booking_user -d booking_db
Get-Content migrations/003_partner_rbac.sql | docker exec -i movie_postgres psql -U booking_user -d booking_db
```

### 3. Start the Go API Server (`:8080`)
```powershell
go run ./cmd/api
```

### 4. Start the Frontend (`:5173`)
In a second terminal:
```powershell
cd frontend
npm install
npm run dev
```
Open **http://localhost:5173** in your browser.

---

## Promoting Users to `PARTNER` or `PLATFORM_ADMIN`

New registrations via `POST /api/v1/auth/register` default to `CUSTOMER`. To test Partner or Platform Admin flows, update a user's role in PostgreSQL and log in again:

```powershell
# Promote to PARTNER
docker exec -it movie_postgres psql -U booking_user -d booking_db -c "UPDATE users SET role = 'PARTNER' WHERE email = 'partner@example.com';"

# Promote to PLATFORM_ADMIN
docker exec -it movie_postgres psql -U booking_user -d booking_db -c "UPDATE users SET role = 'PLATFORM_ADMIN' WHERE email = 'admin@example.com';"
```

---

## API Endpoints

### Public
| Method | Path | Description |
|---|---|---|
| `GET` | `/health` | Database connectivity health check |
| `POST` | `/api/v1/auth/register` | Register a new `CUSTOMER` account |
| `POST` | `/api/v1/auth/login` | Authenticate and receive JWT |
| `GET` | `/api/v1/movies` | List movies (optional `?city=`) |
| `GET` | `/api/v1/movies/{id}/shows` | List shows for a movie (optional `?city=`) |
| `GET` | `/api/v1/shows/{id}/seats` | List ordered seats (expired holds treated as `available`) |

### Customer (`CUSTOMER`)
| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/bookings` | List authenticated customer's bookings |
| `POST` | `/api/v1/bookings` | Atomically hold seats for 5 minutes (`PENDING`) |
| `GET` | `/api/v1/bookings/{id}` | Get booking details & hold expiration |
| `POST` | `/api/v1/bookings/{id}/confirm` | Confirm booking (`CONFIRMED` or `409` if expired) |
| `DELETE` | `/api/v1/bookings/{id}` | Cancel booking and release seats |

### Partner (`PARTNER`)
| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/partner/theatres` | List theatres (and screens) owned by the partner |
| `POST` | `/api/v1/partner/theatres` | Register a new theatre |
| `POST` | `/api/v1/partner/screens` | Add a screen & seats to an owned `ACTIVE` theatre |
| `POST` | `/api/v1/partner/shows` | Schedule a show and initialize `show_seats` |

### Platform Admin (`PLATFORM_ADMIN`)
| Method | Path | Description |
|---|---|---|
| `POST` | `/api/v1/admin/movies` | Add a movie to the global catalog |
| `GET` | `/api/v1/admin/theatres` | List all partner theatres |
| `PATCH` | `/api/v1/admin/theatres/{id}/status` | Update theatre status (`PENDING_APPROVAL`, `ACTIVE`, `SUSPENDED`) |

---

## Running Tests

Run the PostgreSQL concurrency & booking integration tests (seeds 60 seats + 1,000 test users and cleans up automatically):

```powershell
go test -v ./internal/service -run TestBookingConcurrency
```

Build the frontend for production:
```powershell
cd frontend
npm run build
```

.PHONY: up down logs migrate test test-race loadtest-10k

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f api

migrate:
	docker exec -i movie_postgres psql -v ON_ERROR_STOP=1 -U booking_user -d booking_db < migrations/schema.sql

test:
	go test -short ./...

test-race:
	CGO_ENABLED=1 go test -race -short ./...

loadtest-10k:
	go run ./scripts/seed_loadtest.go -users 10000 -rows 12 -cols 10
	k6 run -e BOOK_VUS=300 loadtest/release_day_spike.js

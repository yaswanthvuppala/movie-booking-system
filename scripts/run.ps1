param(
    [Parameter(Mandatory = $true, Position = 0)]
    [ValidateSet("up", "down", "logs", "migrate", "test", "test-race", "loadtest-10k")]
    [string]$Task
)

$ErrorActionPreference = "Stop"

switch ($Task) {
    "up" {
        docker compose up --build -d
        exit $LASTEXITCODE
    }
    "down" {
        docker compose down
        exit $LASTEXITCODE
    }
    "logs" {
        docker compose logs -f api
        exit $LASTEXITCODE
    }
    "migrate" {
        Get-Content migrations/schema.sql -Raw | docker exec -i movie_postgres psql -v ON_ERROR_STOP=1 -U booking_user -d booking_db
        exit $LASTEXITCODE
    }
    "test" {
        go test -short ./...
        exit $LASTEXITCODE
    }
    "test-race" {
        $env:CGO_ENABLED = "1"
        go test -race -short ./...
        exit $LASTEXITCODE
    }
    "loadtest-10k" {
        go run ./scripts/seed_loadtest.go -users 10000 -rows 12 -cols 10
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

        $k6Cmd = Get-Command k6 -ErrorAction SilentlyContinue
        $k6Path = if ($k6Cmd) { $k6Cmd.Source } else { "$env:LOCALAPPDATA\Programs\k6\k6.exe" }
        if (-not (Test-Path $k6Path)) {
            throw "k6 CLI not found on PATH or at $k6Path"
        }

        & $k6Path run -e BOOK_VUS=300 loadtest/release_day_spike.js
        exit $LASTEXITCODE
    }
}


package database

import (
    "context"
    "fmt"
    "net"
    "net/url"
    "time"

    "github.com/jackc/pgx/v5/pgxpool"

    "movie-booking-system/internal/config"
)

func ConnectDB(cfg *config.Config) (*pgxpool.Pool, error) {

    // Create a PostgreSQL connection URL safely
    u := url.URL{
        Scheme: "postgres",
        User: url.UserPassword(
            cfg.DBUser,
            cfg.DBPassword,
        ),
        Host: net.JoinHostPort(
            cfg.DBHost,
            cfg.DBPort,
        ),
        Path: cfg.DBName,
    }

    query := u.Query()
    query.Set("sslmode", cfg.DBSSLMode)
    u.RawQuery = query.Encode()

    // Parse connection configuration
    poolConfig, err := pgxpool.ParseConfig(u.String())
    if err != nil {
        return nil, fmt.Errorf(
            "failed to parse database config: %w", err,
        )
    }

    // Configure connection pool
    maxConns := int32(10)
    if cfg.DBMaxConns > 0 {
        maxConns = int32(cfg.DBMaxConns)
    }
    poolConfig.MaxConns = maxConns
    poolConfig.MinConns = 2
    poolConfig.MaxConnLifetime = time.Hour
    poolConfig.MaxConnIdleTime = 30 * time.Minute

    // Create connection pool
    ctx, cancel := context.WithTimeout(
        context.Background(),
        5*time.Second,
    )
    defer cancel()

    pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
    if err != nil {
        return nil, fmt.Errorf(
            "failed to create database pool: %w", err,
        )
    }

    // Verify database connection
    if err := pool.Ping(ctx); err != nil {
        pool.Close()

        return nil, fmt.Errorf(
            "failed to ping database: %w", err,
        )
    }

    return pool, nil
}

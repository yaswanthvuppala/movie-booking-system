
package config

import (
    "fmt"
    "os"

    "github.com/joho/godotenv"
)

type Config struct {
    AppPort string

    DBHost     string
    DBPort     string
    DBUser     string
    DBPassword string
    DBName     string
    DBSSLMode  string
    RedisAddr  string
    JWTSecret  string
}

func LoadConfig() (*Config, error) {

    // Load environment variables from .env
    if err := godotenv.Load(); err != nil {
        return nil, fmt.Errorf("error loading .env: %w", err)
    }

    cfg := &Config{
        AppPort:    os.Getenv("APP_PORT"),
        DBHost:     os.Getenv("DB_HOST"),
        DBPort:     os.Getenv("DB_PORT"),
        DBUser:     os.Getenv("DB_USER"),
        DBPassword: os.Getenv("DB_PASSWORD"),
        DBName:     os.Getenv("DB_NAME"),
        DBSSLMode:  os.Getenv("DB_SSLMODE"),
        RedisAddr:  os.Getenv("REDIS_ADDR"),
        JWTSecret:  os.Getenv("JWT_SECRET"),
    }

    if cfg.AppPort == "" ||
        cfg.DBHost == "" ||
        cfg.DBPort == "" ||
        cfg.DBUser == "" ||
        cfg.DBPassword == "" ||
        cfg.DBName == "" ||
        cfg.DBSSLMode == "" ||
        cfg.RedisAddr == "" ||
        cfg.JWTSecret == "" {
        return nil, fmt.Errorf("missing required environment configuration")
    }

    return cfg, nil
}

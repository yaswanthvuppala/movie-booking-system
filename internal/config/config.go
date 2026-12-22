
package config

import (
    "errors"
    "fmt"
    "os"
    "strconv"
    "strings"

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
    RedisAddr     string
    JWTSecret     string
    WebhookSecret string

    GoogleClientID string
    OTPSecret      string
    SMTPHost       string
    SMTPPort       int
    SMTPUser       string
    SMTPPass       string
    ResendAPIKey   string
    EmailFrom      string

    AdminName     string
    AdminEmail    string
    AdminPassword string

    RazorpayKeyID         string
    RazorpayKeySecret     string
    RazorpayWebhookSecret string

    RateLimitBookings   int
    RateLimitShowsSeats int
    DBMaxConns          int
    LogLevel            string
}

func LoadConfig() (*Config, error) {

    // Load environment variables from .env when present; ignore missing file in containers.
    if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
        return nil, fmt.Errorf("error loading .env: %w", err)
    }

    cfg := &Config{
        AppPort:       os.Getenv("APP_PORT"),
        DBHost:        os.Getenv("DB_HOST"),
        DBPort:        os.Getenv("DB_PORT"),
        DBUser:        os.Getenv("DB_USER"),
        DBPassword:    os.Getenv("DB_PASSWORD"),
        DBName:        os.Getenv("DB_NAME"),
        DBSSLMode:     os.Getenv("DB_SSLMODE"),
        RedisAddr:     os.Getenv("REDIS_ADDR"),
        JWTSecret:             os.Getenv("JWT_SECRET"),
        WebhookSecret:         os.Getenv("WEBHOOK_SECRET"),
        GoogleClientID:        strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
        OTPSecret:             strings.TrimSpace(os.Getenv("OTP_SECRET")),
        SMTPHost:              strings.TrimSpace(os.Getenv("SMTP_HOST")),
        SMTPPort:              parsePositiveIntEnv("SMTP_PORT", 587),
        SMTPUser:              strings.TrimSpace(os.Getenv("SMTP_USER")),
        SMTPPass:              strings.TrimSpace(os.Getenv("SMTP_PASS")),
        ResendAPIKey:          strings.TrimSpace(os.Getenv("RESEND_API_KEY")),
        EmailFrom:             strings.TrimSpace(os.Getenv("EMAIL_FROM")),
        AdminName:             os.Getenv("ADMIN_NAME"),
        AdminEmail:            os.Getenv("ADMIN_EMAIL"),
        AdminPassword:         os.Getenv("ADMIN_PASSWORD"),
        RazorpayKeyID:         os.Getenv("RAZORPAY_KEY_ID"),
        RazorpayKeySecret:     os.Getenv("RAZORPAY_KEY_SECRET"),
        RazorpayWebhookSecret: os.Getenv("RAZORPAY_WEBHOOK_SECRET"),
        RateLimitBookings:     parsePositiveIntEnv("RATE_LIMIT_BOOKINGS", 5),
        RateLimitShowsSeats:   parsePositiveIntEnv("RATE_LIMIT_SHOWS_SEATS", 60),
        DBMaxConns:            parsePositiveIntEnv("DB_MAX_CONNS", 10),
        LogLevel:              strings.ToUpper(strings.TrimSpace(os.Getenv("LOG_LEVEL"))),
    }
    if cfg.LogLevel == "" {
        cfg.LogLevel = "INFO"
    }

    if cfg.WebhookSecret == "" {
        cfg.WebhookSecret = "dev-webhook-secret-change-in-production"
    }
    if cfg.EmailFrom == "" {
        cfg.EmailFrom = "CineBook <onboarding@resend.dev>"
    }

    if cfg.AdminName == "" {
        cfg.AdminName = "Platform Admin"
    }
    if cfg.AdminEmail == "" {
        cfg.AdminEmail = "admin@cinebook.in"
    }
    if cfg.AdminPassword == "" {
        cfg.AdminPassword = "Admin@12345"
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

    if cfg.OTPSecret != "" && cfg.OTPSecret == cfg.JWTSecret {
        return nil, fmt.Errorf("OTP_SECRET must be distinct from JWT_SECRET")
    }

    return cfg, nil
}

func parsePositiveIntEnv(key string, fallback int) int {
    raw := os.Getenv(key)
    if raw == "" {
        return fallback
    }
    v, err := strconv.Atoi(raw)
    if err != nil || v <= 0 {
        return fallback
    }
    return v
}

package config

import (
	"strings"
	"testing"
)

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_PORT", "8080")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_USER", "user")
	t.Setenv("DB_PASSWORD", "pass")
	t.Setenv("DB_NAME", "db")
	t.Setenv("DB_SSLMODE", "disable")
	t.Setenv("REDIS_ADDR", "127.0.0.1:6380")
	t.Setenv("JWT_SECRET", "jwt-secret-value")
}

func TestLoadConfig_AuthDefaultsAndDistinctOTPSecret(t *testing.T) {
	t.Run("defaults EMAIL_FROM and permits empty optional auth vars", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("OTP_SECRET", "")
		t.Setenv("EMAIL_FROM", "")
		t.Setenv("GOOGLE_CLIENT_ID", "")
		t.Setenv("RESEND_API_KEY", "")

		cfg, err := LoadConfig()
		if err != nil {
			t.Fatalf("expected LoadConfig to succeed, got %v", err)
		}
		if cfg.EmailFrom != "CineBook <onboarding@resend.dev>" {
			t.Fatalf("expected default EmailFrom, got %q", cfg.EmailFrom)
		}
	})

	t.Run("rejects OTP_SECRET equal to JWT_SECRET", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("OTP_SECRET", "jwt-secret-value")

		_, err := LoadConfig()
		if err == nil || !strings.Contains(err.Error(), "OTP_SECRET must be distinct") {
			t.Fatalf("expected distinct OTP_SECRET error, got %v", err)
		}
	})

	t.Run("loads distinct OTP_SECRET and Google/Resend config", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("OTP_SECRET", "separate-otp-secret")
		t.Setenv("GOOGLE_CLIENT_ID", "client-id.apps.googleusercontent.com")
		t.Setenv("RESEND_API_KEY", "re_test_123")
		t.Setenv("EMAIL_FROM", "CineBook <auth@cinebook.in>")

		cfg, err := LoadConfig()
		if err != nil {
			t.Fatalf("expected LoadConfig to succeed, got %v", err)
		}
		if cfg.OTPSecret != "separate-otp-secret" ||
			cfg.GoogleClientID != "client-id.apps.googleusercontent.com" ||
			cfg.ResendAPIKey != "re_test_123" ||
			cfg.EmailFrom != "CineBook <auth@cinebook.in>" ||
			cfg.SMTPPort != 587 {
			t.Fatalf("unexpected auth config values: %+v", cfg)
		}
	})

	t.Run("loads SMTP config", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("SMTP_HOST", "smtp.gmail.com")
		t.Setenv("SMTP_PORT", "465")
		t.Setenv("SMTP_USER", "sender@gmail.com")
		t.Setenv("SMTP_PASS", "abcd1234")

		cfg, err := LoadConfig()
		if err != nil {
			t.Fatalf("expected LoadConfig to succeed, got %v", err)
		}
		if cfg.SMTPHost != "smtp.gmail.com" ||
			cfg.SMTPPort != 465 ||
			cfg.SMTPUser != "sender@gmail.com" ||
			cfg.SMTPPass != "abcd1234" {
			t.Fatalf("unexpected SMTP config values: %+v", cfg)
		}
	})
}


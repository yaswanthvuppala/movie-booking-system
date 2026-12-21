package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	defaultResendEndpoint = "https://api.resend.com/emails"
	defaultEmailTimeout   = 10 * time.Second
	maxErrorBodyBytes     = 4096
)

// EmailSender delivers transactional authentication emails such as OTP codes.
type EmailSender interface {
	SendOTP(ctx context.Context, toEmail, code string) error
}

// ResendEmailSender sends OTP emails via Resend's REST API using stdlib net/http.
type ResendEmailSender struct {
	apiKey   string
	from     string
	endpoint string
	client   *http.Client
}

// NewResendEmailSender creates a ResendEmailSender with a 10-second HTTP timeout.
func NewResendEmailSender(apiKey, from string) *ResendEmailSender {
	return &ResendEmailSender{
		apiKey:   strings.TrimSpace(apiKey),
		from:     strings.TrimSpace(from),
		endpoint: defaultResendEndpoint,
		client:   &http.Client{Timeout: defaultEmailTimeout},
	}
}

type resendEmailPayload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html"`
}

func (s *ResendEmailSender) SendOTP(ctx context.Context, toEmail, code string) error {
	if s == nil || s.apiKey == "" {
		return errors.New("resend api key is not configured")
	}
	if s.from == "" {
		return errors.New("email sender from address is required")
	}

	safeCode := html.EscapeString(code)
	body, err := json.Marshal(resendEmailPayload{
		From:    s.from,
		To:      []string{toEmail},
		Subject: "Your CineBook verification code",
		Text:    fmt.Sprintf("Your CineBook sign-in code is %s. It expires in 5 minutes.", code),
		HTML:    fmt.Sprintf("<p>Your CineBook sign-in code is <strong>%s</strong>.</p><p>It expires in 5 minutes.</p>", safeCode),
	})
	if err != nil {
		return fmt.Errorf("marshal resend email payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build resend email request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("send resend email request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
		return fmt.Errorf("resend email api returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// LogEmailSender logs OTP codes at INFO level for offline local development.
type LogEmailSender struct{}

// NewLogEmailSender creates a local development EmailSender that logs OTP codes.
func NewLogEmailSender() *LogEmailSender {
	return &LogEmailSender{}
}

func (s *LogEmailSender) SendOTP(_ context.Context, toEmail, code string) error {
	slog.Info("dev otp email", "to", toEmail, "code", code)
	return nil
}


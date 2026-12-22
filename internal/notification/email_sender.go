package notification

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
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

// SMTPEmailSender sends OTP emails through an SMTP server (e.g., smtp.gmail.com:587)
// using Go's standard library net/smtp with STARTTLS (or implicit TLS on port 465).
type SMTPEmailSender struct {
	host string
	port int
	user string
	pass string
	from string
}

// NewSMTPEmailSender creates an SMTPEmailSender. If from is empty, user is used.
func NewSMTPEmailSender(host string, port int, user, pass, from string) *SMTPEmailSender {
	if port <= 0 {
		port = 587
	}
	trimmedUser := strings.TrimSpace(user)
	trimmedFrom := strings.TrimSpace(from)
	if trimmedFrom == "" {
		trimmedFrom = trimmedUser
	}
	return &SMTPEmailSender{
		host: strings.TrimSpace(host),
		port: port,
		user: trimmedUser,
		pass: pass,
		from: trimmedFrom,
	}
}

func (s *SMTPEmailSender) SendOTP(ctx context.Context, toEmail, code string) error {
	if s == nil || s.host == "" || s.user == "" || s.pass == "" {
		return errors.New("smtp email sender is not fully configured")
	}

	toAddr := strings.TrimSpace(toEmail)
	if strings.ContainsAny(toAddr, "\r\n") || strings.ContainsAny(s.from, "\r\n") || strings.ContainsAny(code, "\r\n") {
		return errors.New("invalid header characters in otp email")
	}

	parsedFrom, err := mail.ParseAddress(s.from)
	if err != nil {
		return fmt.Errorf("parse smtp from address: %w", err)
	}
	parsedTo, err := mail.ParseAddress(toAddr)
	if err != nil {
		return fmt.Errorf("parse smtp recipient address: %w", err)
	}

	dialCtx, cancel := context.WithTimeout(ctx, defaultEmailTimeout)
	defer cancel()

	addr := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	tlsCfg := &tls.Config{
		ServerName: s.host,
		MinVersion: tls.VersionTLS12,
	}

	var conn net.Conn
	if s.port == 465 {
		tlsDialer := &tls.Dialer{
			NetDialer: &net.Dialer{Timeout: defaultEmailTimeout},
			Config:    tlsCfg,
		}
		conn, err = tlsDialer.DialContext(dialCtx, "tcp", addr)
	} else {
		netDialer := &net.Dialer{Timeout: defaultEmailTimeout}
		conn, err = netDialer.DialContext(dialCtx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("dial smtp server %s: %w", addr, err)
	}
	defer conn.Close()

	if deadline, ok := dialCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return fmt.Errorf("create smtp client: %w", err)
	}
	defer client.Close()

	if s.port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		} else if !isLoopbackHost(s.host) {
			return errors.New("smtp server does not support STARTTLS")
		}
	}

	auth := smtp.PlainAuth("", s.user, s.pass, s.host)
	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}
	if err := client.Mail(parsedFrom.Address); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(parsedTo.Address); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}

	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}

	msg := buildOTPMIMEMessage(s.from, parsedTo.Address, code)
	if _, err := wc.Write(msg); err != nil {
		_ = wc.Close()
		return fmt.Errorf("write smtp message: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("finalize smtp message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}
	return nil
}

func buildOTPMIMEMessage(from, to, code string) []byte {
	const boundary = "cinebook-otp-boundary"
	safeCode := html.EscapeString(code)
	textBody := fmt.Sprintf("Your CineBook sign-in code is %s. It expires in 5 minutes.", code)
	htmlBody := fmt.Sprintf("<p>Your CineBook sign-in code is <strong>%s</strong>.</p><p>It expires in 5 minutes.</p>", safeCode)

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", to)
	fmt.Fprintf(&buf, "Subject: Your CineBook verification code\r\n")
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%q\r\n", boundary)
	fmt.Fprintf(&buf, "\r\n")
	fmt.Fprintf(&buf, "--%s\r\n", boundary)
	fmt.Fprintf(&buf, "Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	fmt.Fprintf(&buf, "%s\r\n\r\n", textBody)
	fmt.Fprintf(&buf, "--%s\r\n", boundary)
	fmt.Fprintf(&buf, "Content-Type: text/html; charset=UTF-8\r\n\r\n")
	fmt.Fprintf(&buf, "%s\r\n\r\n", htmlBody)
	fmt.Fprintf(&buf, "--%s--\r\n", boundary)
	return buf.Bytes()
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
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


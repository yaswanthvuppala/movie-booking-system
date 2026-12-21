package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResendEmailSender_SendOTP(t *testing.T) {
	var gotAuth, gotContentType string
	var gotPayload resendEmailPayload

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"email_123"}`))
	}))
	defer srv.Close()

	sender := NewResendEmailSender("re_test_secret", "CineBook <onboarding@resend.dev>")
	sender.endpoint = srv.URL

	if err := sender.SendOTP(context.Background(), "alice@example.com", "482910"); err != nil {
		t.Fatalf("SendOTP failed: %v", err)
	}
	if gotAuth != "Bearer re_test_secret" {
		t.Fatalf("Authorization = %q, want Bearer re_test_secret", gotAuth)
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotPayload.From != "CineBook <onboarding@resend.dev>" || len(gotPayload.To) != 1 || gotPayload.To[0] != "alice@example.com" {
		t.Fatalf("unexpected payload headers: %+v", gotPayload)
	}
	if !strings.Contains(gotPayload.Text, "482910") || !strings.Contains(gotPayload.HTML, "482910") {
		t.Fatalf("expected OTP code in text and html bodies: %+v", gotPayload)
	}
}

func TestResendEmailSender_Non2xxReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"invalid domain"}`))
	}))
	defer srv.Close()

	sender := NewResendEmailSender("re_test_secret", "CineBook <onboarding@resend.dev>")
	sender.endpoint = srv.URL

	err := sender.SendOTP(context.Background(), "alice@example.com", "123456")
	if err == nil || !strings.Contains(err.Error(), "status 422") {
		t.Fatalf("expected status 422 error, got %v", err)
	}
}

func TestLogEmailSender_SendOTP(t *testing.T) {
	sender := NewLogEmailSender()
	if err := sender.SendOTP(context.Background(), "dev@example.com", "654321"); err != nil {
		t.Fatalf("LogEmailSender.SendOTP failed: %v", err)
	}
}


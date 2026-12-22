package notification

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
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

func TestSMTPEmailSender_SendOTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock smtp: %v", err)
	}
	defer ln.Close()

	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split host/port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	var gotMailFrom, gotRcptTo, gotAuth, gotBody string
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()

		reader := bufio.NewReader(conn)
		writeLine := func(s string) {
			_, _ = conn.Write([]byte(s + "\r\n"))
		}

		writeLine("220 localhost ESMTP mock")
		for {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			switch {
			case strings.HasPrefix(line, "EHLO"):
				writeLine("250-localhost")
				writeLine("250 AUTH PLAIN")
			case strings.HasPrefix(line, "AUTH PLAIN "):
				gotAuth = strings.TrimPrefix(line, "AUTH PLAIN ")
				writeLine("235 Authentication successful")
			case strings.HasPrefix(line, "MAIL FROM:"):
				gotMailFrom = line
				writeLine("250 OK")
			case strings.HasPrefix(line, "RCPT TO:"):
				gotRcptTo = line
				writeLine("250 OK")
			case line == "DATA":
				writeLine("354 End data with <CR><LF>.<CR><LF>")
				var body strings.Builder
				for {
					dataLine, dErr := reader.ReadString('\n')
					if dErr != nil {
						return
					}
					if strings.TrimRight(dataLine, "\r\n") == "." {
						break
					}
					body.WriteString(dataLine)
				}
				gotBody = body.String()
				writeLine("250 Queued")
			case line == "QUIT":
				writeLine("221 Bye")
				return
			default:
				writeLine("250 OK")
			}
		}
	}()

	sender := NewSMTPEmailSender("127.0.0.1", port, "sender@gmail.com", "app-pass-123", "CineBook <sender@gmail.com>")
	if err := sender.SendOTP(context.Background(), "alice@example.com", "697415"); err != nil {
		t.Fatalf("SMTPEmailSender.SendOTP failed: %v", err)
	}
	<-done

	wantAuth := base64.StdEncoding.EncodeToString([]byte("\x00sender@gmail.com\x00app-pass-123"))
	if gotAuth != wantAuth {
		t.Fatalf("AUTH PLAIN = %q, want %q", gotAuth, wantAuth)
	}
	if !strings.Contains(gotMailFrom, "<sender@gmail.com>") {
		t.Fatalf("unexpected MAIL FROM: %q", gotMailFrom)
	}
	if !strings.Contains(gotRcptTo, "<alice@example.com>") {
		t.Fatalf("unexpected RCPT TO: %q", gotRcptTo)
	}
	if !strings.Contains(gotBody, "From: CineBook <sender@gmail.com>") ||
		!strings.Contains(gotBody, "To: alice@example.com") ||
		!strings.Contains(gotBody, "697415") {
		t.Fatalf("unexpected message body: %s", gotBody)
	}
}

func TestSMTPEmailSender_RejectsHeaderInjection(t *testing.T) {
	sender := NewSMTPEmailSender("127.0.0.1", 587, "sender@gmail.com", "pass", "sender@gmail.com")
	if err := sender.SendOTP(context.Background(), "alice@example.com\r\nBcc: evil@example.com", "123456"); err == nil {
		t.Fatal("expected error for CRLF in recipient email")
	}
}

func TestLogEmailSender_SendOTP(t *testing.T) {
	sender := NewLogEmailSender()
	if err := sender.SendOTP(context.Background(), "dev@example.com", "654321"); err != nil {
		t.Fatalf("LogEmailSender.SendOTP failed: %v", err)
	}
}


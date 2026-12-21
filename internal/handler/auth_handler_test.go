package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/service"
)

type stubTokenVerifier struct {
	payload *service.TokenPayload
	err     error
}

func (v *stubTokenVerifier) Verify(_ context.Context, _, _ string) (*service.TokenPayload, error) {
	if v.err != nil {
		return nil, v.err
	}
	return v.payload, nil
}

func TestAuthHandler_GoogleLoginStrictBodyAndResponses(t *testing.T) {
	userRepo := &memUserRepo{users: make(map[string]*domain.User)}
	authSvc := service.NewAuthService(userRepo, "handler-jwt-secret")
	authSvc.ConfigureGoogleAuth("test-client-id", &stubTokenVerifier{
		payload: &service.TokenPayload{
			Sub:           "google-sub-handler",
			Email:         "google@example.com",
			EmailVerified: true,
			Name:          "Google Tester",
		},
	})
	h := NewAuthHandler(authSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/google", h.GoogleLogin)

	// Reject untrusted extra fields like email/role.
	badBody := []byte(`{"id_token":"tok","email":"spoof@evil.com","role":"PLATFORM_ADMIN"}`)
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader(badBody))
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when unexpected fields sent, got %d: %s", recBad.Code, recBad.Body.String())
	}

	// Valid token returns 200 OK with JWT.
	goodBody := []byte(`{"id_token":"valid-token"}`)
	reqGood := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader(goodBody))
	recGood := httptest.NewRecorder()
	mux.ServeHTTP(recGood, reqGood)
	if recGood.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", recGood.Code, recGood.Body.String())
	}

	// Unconfigured Google auth returns 503.
	unconfiguredSvc := service.NewAuthService(&memUserRepo{users: make(map[string]*domain.User)}, "handler-jwt-secret")
	uh := NewAuthHandler(unconfiguredSvc)
	reqUnconf := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader(goodBody))
	recUnconf := httptest.NewRecorder()
	uh.GoogleLogin(recUnconf, reqUnconf)
	if recUnconf.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d: %s", recUnconf.Code, recUnconf.Body.String())
	}
}

func TestAuthHandler_OTPValidationAndUnconfigured(t *testing.T) {
	userRepo := &memUserRepo{users: make(map[string]*domain.User)}
	authSvc := service.NewAuthService(userRepo, "handler-jwt-secret")
	h := NewAuthHandler(authSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/otp/send", h.SendOTP)
	mux.HandleFunc("POST /api/v1/auth/otp/verify", h.VerifyOTP)

	// Unconfigured OTP returns 503.
	reqSend := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewBufferString(`{"email":"a@b.com"}`))
	recSend := httptest.NewRecorder()
	mux.ServeHTTP(recSend, reqSend)
	if recSend.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d: %s", recSend.Code, recSend.Body.String())
	}

	// Invalid code returns 503 when unconfigured, or 400 when configured.
	rdb := openTestRedisForSSE(t)
	_ = authSvc.ConfigureOTP(rdb, "handler-distinct-otp-secret", &noopEmailSender{})

	reqBadCode := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/verify", bytes.NewBufferString(`{"email":"a@b.com","code":"abc"}`))
	recBadCode := httptest.NewRecorder()
	mux.ServeHTTP(recBadCode, reqBadCode)
	if recBadCode.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for non-6-digit code, got %d: %s", recBadCode.Code, recBadCode.Body.String())
	}

	// Unique email + IP for send -> 200 generic message, then immediate resend -> 429 with Retry-After.
	tag := uuid.NewString()[:8]
	email := "otp_h_" + tag + "@example.com"
	ip := "198.51.100.42"
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), "otp:hash:"+email, "otp:attempts:"+email, "otp:cooldown:"+email, "rl:otp:email:"+email, "rl:otp:ip:"+ip).Err()
	})

	body := bytes.NewBufferString(`{"email":"` + email + `"}`)
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", body)
	req1.Header.Set("X-Real-IP", ip)
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on first send, got %d: %s", rec1.Code, rec1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/otp/send", bytes.NewBufferString(`{"email":"`+email+`"}`))
	req2.Header.Set("X-Real-IP", ip)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests || rec2.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After on cooldown, got %d Retry-After=%q body=%s", rec2.Code, rec2.Header().Get("Retry-After"), rec2.Body.String())
	}
}

type noopEmailSender struct{}

func (s *noopEmailSender) SendOTP(context.Context, string, string) error { return nil }


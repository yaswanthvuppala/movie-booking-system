package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"movie-booking-system/internal/domain"
)

type fakeUserRepo struct {
	usersByEmail map[string]*domain.User
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{usersByEmail: make(map[string]*domain.User)}
}

func (r *fakeUserRepo) Create(_ context.Context, user *domain.User) error {
	if _, exists := r.usersByEmail[user.Email]; exists {
		return domain.ErrEmailAlreadyExists
	}
	user.ID = uuid.New()
	copyUser := *user
	r.usersByEmail[user.Email] = &copyUser
	return nil
}

func (r *fakeUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	u, ok := r.usersByEmail[email]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

func (r *fakeUserRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	for _, u := range r.usersByEmail {
		if u.ID == id {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (r *fakeUserRepo) GetByGoogleSub(_ context.Context, googleSub string) (*domain.User, error) {
	for _, u := range r.usersByEmail {
		if u.GoogleSub != nil && *u.GoogleSub == googleSub {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (r *fakeUserRepo) LinkGoogleAccount(_ context.Context, id uuid.UUID, googleSub string) (*domain.User, error) {
	for _, u := range r.usersByEmail {
		if u.ID == id {
			if u.GoogleSub != nil && *u.GoogleSub != googleSub {
				return nil, domain.ErrGoogleAccountConflict
			}
			sub := googleSub
			u.GoogleSub = &sub
			u.EmailVerified = true
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (r *fakeUserRepo) MarkEmailVerified(_ context.Context, id uuid.UUID) (*domain.User, error) {
	for _, u := range r.usersByEmail {
		if u.ID == id {
			u.EmailVerified = true
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (r *fakeUserRepo) UpdateProfile(_ context.Context, id uuid.UUID, name string, passwordHash *string) (*domain.User, error) {
	for _, u := range r.usersByEmail {
		if u.ID == id {
			u.Name = name
			if passwordHash != nil {
				u.PasswordHash = *passwordHash
			}
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func TestAuthServiceRegisterRoles(t *testing.T) {
	ctx := context.Background()

	t.Run("defaults empty role to CUSTOMER", func(t *testing.T) {
		svc := NewAuthService(newFakeUserRepo(), "test-secret")
		user, token, err := svc.Register(ctx, "Alice", "alice@example.com", "password123", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if user.Role != domain.RoleCustomer {
			t.Fatalf("expected role %s, got %s", domain.RoleCustomer, user.Role)
		}
		claims, err := svc.ValidateToken(token)
		if err != nil || claims.Role != domain.RoleCustomer {
			t.Fatalf("expected valid token with role %s, got claims=%v err=%v", domain.RoleCustomer, claims, err)
		}
	})

	t.Run("registers PARTNER role case-insensitively", func(t *testing.T) {
		svc := NewAuthService(newFakeUserRepo(), "test-secret")
		user, token, err := svc.Register(ctx, "Partner One", "partner@example.com", "password123", "partner")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if user.Role != domain.RolePartner {
			t.Fatalf("expected role %s, got %s", domain.RolePartner, user.Role)
		}
		claims, err := svc.ValidateToken(token)
		if err != nil || claims.Role != domain.RolePartner {
			t.Fatalf("expected valid token with role %s, got claims=%v err=%v", domain.RolePartner, claims, err)
		}
	})

	t.Run("rejects PLATFORM_ADMIN and unknown roles", func(t *testing.T) {
		svc := NewAuthService(newFakeUserRepo(), "test-secret")
		for _, badRole := range []domain.Role{domain.RolePlatformAdmin, "ADMIN", "MODERATOR"} {
			_, _, err := svc.Register(ctx, "Bad", "bad@example.com", "password123", badRole)
			if !errors.Is(err, ErrInvalidRegistrationRole) {
				t.Fatalf("expected ErrInvalidRegistrationRole for %q, got %v", badRole, err)
			}
		}
	})
}

func TestAuthServiceProfileAndAdminSeed(t *testing.T) {
	ctx := context.Background()
	svc := NewAuthService(newFakeUserRepo(), "test-secret")

	if err := svc.EnsureAdminSeed(ctx, "Platform Admin", "admin@cinebook.in", "Admin@12345"); err != nil {
		t.Fatalf("EnsureAdminSeed failed: %v", err)
	}
	// Idempotent second call
	if err := svc.EnsureAdminSeed(ctx, "Platform Admin", "admin@cinebook.in", "Admin@12345"); err != nil {
		t.Fatalf("second EnsureAdminSeed failed: %v", err)
	}

	adminUser, _, err := svc.Login(ctx, "admin@cinebook.in", "Admin@12345")
	if err != nil {
		t.Fatalf("admin Login failed: %v", err)
	}
	if adminUser.Role != domain.RolePlatformAdmin {
		t.Fatalf("expected role %s, got %s", domain.RolePlatformAdmin, adminUser.Role)
	}

	updated, err := svc.UpdateProfile(ctx, adminUser.ID, "Updated Admin", "Admin@12345", "NewAdmin@12345")
	if err != nil {
		t.Fatalf("UpdateProfile failed: %v", err)
	}
	if updated.Name != "Updated Admin" {
		t.Fatalf("expected updated name, got %s", updated.Name)
	}

	if _, _, err := svc.Login(ctx, "admin@cinebook.in", "NewAdmin@12345"); err != nil {
		t.Fatalf("login with new password failed: %v", err)
	}
}

type mockTokenVerifier struct {
	payload *TokenPayload
	err     error
}

func (m *mockTokenVerifier) Verify(_ context.Context, _, _ string) (*TokenPayload, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.payload, nil
}

type capturingEmailSender struct {
	mu       sync.Mutex
	sent     []struct{ to, code string }
	sendErr  error
}

func (s *capturingEmailSender) SendOTP(_ context.Context, toEmail, code string) error {
	if s.sendErr != nil {
		return s.sendErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, struct{ to, code string }{to: toEmail, code: code})
	return nil
}

func (s *capturingEmailSender) lastCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sent) == 0 {
		return ""
	}
	return s.sent[len(s.sent)-1].code
}

func (s *capturingEmailSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

func TestGoogleAuth_AccountCreationAndLinking(t *testing.T) {
	ctx := context.Background()
	const clientID = "test-google-client-id"

	t.Run("creates new CUSTOMER account for unseen Google user", func(t *testing.T) {
		repo := newFakeUserRepo()
		svc := NewAuthService(repo, "jwt-secret")
		svc.ConfigureGoogleAuth(clientID, &mockTokenVerifier{
			payload: &TokenPayload{
				Sub:           "google-sub-123",
				Email:         "NewUser@Example.com",
				EmailVerified: true,
				Name:          "New Google User",
			},
		})

		user, token, err := svc.LoginWithGoogle(ctx, "valid-id-token")
		if err != nil {
			t.Fatalf("LoginWithGoogle failed: %v", err)
		}
		if user.Email != "newuser@example.com" || user.Role != domain.RoleCustomer ||
			user.AuthProvider != domain.AuthProviderGoogle || !user.EmailVerified ||
			user.PasswordHash != "" || user.GoogleSub == nil || *user.GoogleSub != "google-sub-123" {
			t.Fatalf("unexpected created Google user: %+v", user)
		}

		claims, err := svc.ValidateToken(token)
		if err != nil || claims.UserID != user.ID || claims.Role != domain.RoleCustomer {
			t.Fatalf("invalid issued JWT: claims=%+v err=%v", claims, err)
		}

		// Password login must cleanly reject passwordless Google accounts.
		if _, _, err := svc.Login(ctx, "newuser@example.com", "anypassword"); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("expected ErrInvalidCredentials for passwordless account, got %v", err)
		}
	})

	t.Run("links existing local PARTNER user without overwriting role or password_hash", func(t *testing.T) {
		repo := newFakeUserRepo()
		svc := NewAuthService(repo, "jwt-secret")
		localUser, _, err := svc.Register(ctx, "Local Partner", "partner@cinebook.in", "StrongPass1!", domain.RolePartner)
		if err != nil {
			t.Fatalf("seed local partner: %v", err)
		}
		origHash := localUser.PasswordHash

		svc.ConfigureGoogleAuth(clientID, &mockTokenVerifier{
			payload: &TokenPayload{
				Sub:           "google-sub-partner",
				Email:         "partner@cinebook.in",
				EmailVerified: true,
				Name:          "Spoofed Name",
			},
		})

		linked, token, err := svc.LoginWithGoogle(ctx, "valid-id-token")
		if err != nil {
			t.Fatalf("LoginWithGoogle link failed: %v", err)
		}
		if linked.ID != localUser.ID || linked.Role != domain.RolePartner ||
			linked.PasswordHash != origHash || linked.AuthProvider != domain.AuthProviderLocal ||
			!linked.EmailVerified || linked.GoogleSub == nil || *linked.GoogleSub != "google-sub-partner" {
			t.Fatalf("linked user unexpectedly mutated: got=%+v origHash=%q", linked, origHash)
		}
		if claims, err := svc.ValidateToken(token); err != nil || claims.Role != domain.RolePartner {
			t.Fatalf("expected PARTNER JWT, got claims=%+v err=%v", claims, err)
		}
		// Original password must still work.
		if _, _, err := svc.Login(ctx, "partner@cinebook.in", "StrongPass1!"); err != nil {
			t.Fatalf("expected local password login to continue working after link, got %v", err)
		}
	})

	t.Run("rejects conflicting google_sub for already-linked email", func(t *testing.T) {
		repo := newFakeUserRepo()
		svc := NewAuthService(repo, "jwt-secret")
		existingSub := "google-sub-owner"
		_ = repo.Create(ctx, &domain.User{
			Name:          "Owner",
			Email:         "owner@cinebook.in",
			Role:          domain.RoleCustomer,
			AuthProvider:  domain.AuthProviderGoogle,
			EmailVerified: true,
			GoogleSub:     &existingSub,
		})

		svc.ConfigureGoogleAuth(clientID, &mockTokenVerifier{
			payload: &TokenPayload{
				Sub:           "google-sub-attacker",
				Email:         "owner@cinebook.in",
				EmailVerified: true,
			},
		})

		if _, _, err := svc.LoginWithGoogle(ctx, "valid-id-token"); !errors.Is(err, domain.ErrGoogleAccountConflict) {
			t.Fatalf("expected ErrGoogleAccountConflict, got %v", err)
		}
	})

	t.Run("rejects unverified email, empty email, and verifier errors", func(t *testing.T) {
		repo := newFakeUserRepo()
		svc := NewAuthService(repo, "jwt-secret")

		for _, tc := range []struct {
			name     string
			verifier TokenVerifier
			wantErr  error
		}{
			{
				name:     "email_verified false",
				verifier: &mockTokenVerifier{payload: &TokenPayload{Sub: "s1", Email: "u@example.com", EmailVerified: false}},
				wantErr:  ErrGoogleEmailNotVerified,
			},
			{
				name:     "empty email",
				verifier: &mockTokenVerifier{payload: &TokenPayload{Sub: "s1", Email: "", EmailVerified: true}},
				wantErr:  ErrGoogleEmailNotVerified,
			},
			{
				name:     "verifier error",
				verifier: &mockTokenVerifier{err: errors.New("bad signature")},
				wantErr:  ErrInvalidGoogleToken,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc.ConfigureGoogleAuth(clientID, tc.verifier)
				if _, _, err := svc.LoginWithGoogle(ctx, "tok"); !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected %v, got %v", tc.wantErr, err)
				}
			})
		}
	})
}

func openTestRedisForAuth(t *testing.T) *redis.Client {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping Redis OTP integration test in short mode")
	}
	_ = godotenv.Load("../../.env")
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6380"
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		t.Skipf("skipping OTP Redis test; Redis unavailable at %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

func cleanupOTPKeys(t *testing.T, rdb *redis.Client, emails []string, ips []string) {
	t.Helper()
	t.Cleanup(func() {
		var keys []string
		for _, e := range emails {
			keys = append(keys, otpHashKey(e), otpAttemptsKey(e), otpCooldownKey(e), otpEmailLimitKey(e))
		}
		for _, ip := range ips {
			keys = append(keys, otpIPLimitKey(ip))
		}
		if len(keys) > 0 {
			_ = rdb.Del(context.Background(), keys...).Err()
		}
	})
}

func TestOTP_ConfigureRejectsSameSecretAsJWT(t *testing.T) {
	svc := NewAuthService(newFakeUserRepo(), "same-secret")
	if err := svc.ConfigureOTP(nil, "same-secret", &capturingEmailSender{}); err == nil {
		t.Fatal("expected ConfigureOTP to reject OTP_SECRET == JWT_SECRET")
	}
}

func TestOTP_ValidReplayExpiredLockoutAndCooldown(t *testing.T) {
	rdb := openTestRedisForAuth(t)
	ctx := context.Background()

	tag := uuid.NewString()[:8]
	ip := "203.0.113." + fmt.Sprintf("%d", (time.Now().UnixNano()%200)+10)

	t.Run("valid OTP creates CUSTOMER and replay is rejected", func(t *testing.T) {
		email := fmt.Sprintf("otp_valid_%s@example.com", tag)
		cleanupOTPKeys(t, rdb, []string{email}, []string{ip + "_v"})

		sender := &capturingEmailSender{}
		svc := NewAuthService(newFakeUserRepo(), "jwt-secret")
		if err := svc.ConfigureOTP(rdb, "distinct-otp-secret", sender); err != nil {
			t.Fatalf("ConfigureOTP: %v", err)
		}

		if _, err := svc.SendOTP(ctx, "  "+email+"  ", ip+"_v"); err != nil {
			t.Fatalf("SendOTP failed: %v", err)
		}
		code := sender.lastCode()
		if len(code) != 6 {
			t.Fatalf("expected 6-digit OTP, got %q", code)
		}

		user, token, err := svc.VerifyOTP(ctx, email, code)
		if err != nil {
			t.Fatalf("VerifyOTP failed: %v", err)
		}
		if user.Role != domain.RoleCustomer || user.AuthProvider != domain.AuthProviderOTP || !user.EmailVerified || user.PasswordHash != "" {
			t.Fatalf("unexpected OTP user: %+v", user)
		}
		if _, err := svc.ValidateToken(token); err != nil {
			t.Fatalf("expected valid JWT, got %v", err)
		}

		// Replay must fail because otp:hash and otp:attempts were atomically deleted.
		if _, _, err := svc.VerifyOTP(ctx, email, code); !errors.Is(err, ErrOTPInvalidOrExpired) {
			t.Fatalf("expected ErrOTPInvalidOrExpired on replay, got %v", err)
		}
	})

	t.Run("expired OTP is rejected", func(t *testing.T) {
		email := fmt.Sprintf("otp_exp_%s@example.com", tag)
		cleanupOTPKeys(t, rdb, []string{email}, []string{ip + "_e"})

		sender := &capturingEmailSender{}
		svc := NewAuthService(newFakeUserRepo(), "jwt-secret")
		_ = svc.ConfigureOTP(rdb, "distinct-otp-secret", sender)

		if _, err := svc.SendOTP(ctx, email, ip+"_e"); err != nil {
			t.Fatalf("SendOTP failed: %v", err)
		}
		code := sender.lastCode()
		_ = rdb.Del(ctx, otpHashKey(email)).Err()

		if _, _, err := svc.VerifyOTP(ctx, email, code); !errors.Is(err, ErrOTPInvalidOrExpired) {
			t.Fatalf("expected ErrOTPInvalidOrExpired for expired OTP, got %v", err)
		}
	})

	t.Run("brute-force lockout after 5 wrong attempts deletes hash", func(t *testing.T) {
		email := fmt.Sprintf("otp_lock_%s@example.com", tag)
		cleanupOTPKeys(t, rdb, []string{email}, []string{ip + "_l"})

		sender := &capturingEmailSender{}
		svc := NewAuthService(newFakeUserRepo(), "jwt-secret")
		_ = svc.ConfigureOTP(rdb, "distinct-otp-secret", sender)

		if _, err := svc.SendOTP(ctx, email, ip+"_l"); err != nil {
			t.Fatalf("SendOTP failed: %v", err)
		}
		realCode := sender.lastCode()
		wrongCode := "000000"
		if realCode == wrongCode {
			wrongCode = "999999"
		}

		for i := 1; i <= 5; i++ {
			if _, _, err := svc.VerifyOTP(ctx, email, wrongCode); !errors.Is(err, ErrOTPInvalidOrExpired) {
				t.Fatalf("attempt %d: expected ErrOTPInvalidOrExpired, got %v", i, err)
			}
		}

		// 6th attempt (even with the real code) locks out and deletes otp:hash:<email>.
		if _, _, err := svc.VerifyOTP(ctx, email, realCode); !errors.Is(err, ErrOTPTooManyAttempts) {
			t.Fatalf("6th attempt: expected ErrOTPTooManyAttempts, got %v", err)
		}
		exists, err := rdb.Exists(ctx, otpHashKey(email)).Result()
		if err != nil || exists != 0 {
			t.Fatalf("expected otp:hash to be deleted on lockout, exists=%d err=%v", exists, err)
		}
	})

	t.Run("60s resend cooldown and per-email 3/15m limit", func(t *testing.T) {
		email := fmt.Sprintf("otp_cd_%s@example.com", tag)
		cleanupOTPKeys(t, rdb, []string{email}, []string{ip + "_c"})

		sender := &capturingEmailSender{}
		svc := NewAuthService(newFakeUserRepo(), "jwt-secret")
		_ = svc.ConfigureOTP(rdb, "distinct-otp-secret", sender)

		if _, err := svc.SendOTP(ctx, email, ip+"_c"); err != nil {
			t.Fatalf("1st SendOTP failed: %v", err)
		}
		// Immediate retry must hit 60s cooldown without sending a second email.
		retryAfter, err := svc.SendOTP(ctx, email, ip+"_c")
		if !errors.Is(err, ErrOTPCooldown) || retryAfter <= 0 || retryAfter > 60*time.Second {
			t.Fatalf("expected ErrOTPCooldown with TTL in (0,60s], got err=%v retryAfter=%v", err, retryAfter)
		}
		if sender.count() != 1 {
			t.Fatalf("expected only 1 email sent during cooldown, got %d", sender.count())
		}

		// Simulate 60s passing by clearing cooldown; 2nd and 3rd succeed, 4th hits 3/15m email limit.
		_ = rdb.Del(ctx, otpCooldownKey(email)).Err()
		if _, err := svc.SendOTP(ctx, email, ip+"_c"); err != nil {
			t.Fatalf("2nd SendOTP failed: %v", err)
		}
		_ = rdb.Del(ctx, otpCooldownKey(email)).Err()
		if _, err := svc.SendOTP(ctx, email, ip+"_c"); err != nil {
			t.Fatalf("3rd SendOTP failed: %v", err)
		}
		_ = rdb.Del(ctx, otpCooldownKey(email)).Err()
		if _, err := svc.SendOTP(ctx, email, ip+"_c"); !errors.Is(err, ErrOTPRateLimited) {
			t.Fatalf("4th SendOTP: expected ErrOTPRateLimited, got %v", err)
		}
	})

	t.Run("per-IP 10/15m rate limit enforced across distinct emails", func(t *testing.T) {
		limitIP := ip + "_ip"
		var emails []string
		for i := 1; i <= 11; i++ {
			emails = append(emails, fmt.Sprintf("otp_ip_%d_%s@example.com", i, tag))
		}
		cleanupOTPKeys(t, rdb, emails, []string{limitIP})

		sender := &capturingEmailSender{}
		svc := NewAuthService(newFakeUserRepo(), "jwt-secret")
		_ = svc.ConfigureOTP(rdb, "distinct-otp-secret", sender)

		for i := 0; i < 10; i++ {
			if _, err := svc.SendOTP(ctx, emails[i], limitIP); err != nil {
				t.Fatalf("IP request %d failed unexpectedly: %v", i+1, err)
			}
		}
		if _, err := svc.SendOTP(ctx, emails[10], limitIP); !errors.Is(err, ErrOTPRateLimited) {
			t.Fatalf("11th IP request: expected ErrOTPRateLimited, got %v", err)
		}
	})
}

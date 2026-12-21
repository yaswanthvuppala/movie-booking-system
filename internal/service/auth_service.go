package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/notification"
)

const (
	otpTTL               = 5 * time.Minute
	otpCooldownTTL       = 60 * time.Second
	otpRateLimitWindow   = 15 * time.Minute
	otpMaxIPRequests     = 10
	otpMaxEmailRequests  = 3
	otpMaxVerifyAttempts = 5
)

var (
	ErrInvalidToken            = errors.New("invalid or expired token")
	ErrInvalidRegistrationRole = errors.New("role must be CUSTOMER or PARTNER")

	ErrGoogleAuthNotConfigured = errors.New("google sign-in is not configured")
	ErrInvalidGoogleToken      = errors.New("invalid Google ID token")
	ErrGoogleEmailNotVerified  = errors.New("Google email address is missing or not verified")

	ErrOTPNotConfigured    = errors.New("email OTP sign-in is not configured")
	ErrInvalidEmail        = errors.New("valid email is required")
	ErrInvalidOTPCode      = errors.New("verification code must be 6 digits")
	ErrOTPCooldown         = errors.New("please wait before requesting another verification code")
	ErrOTPRateLimited      = errors.New("too many OTP requests, please try again later")
	ErrOTPTooManyAttempts  = errors.New("too many invalid verification attempts")
	ErrOTPInvalidOrExpired = errors.New("invalid or expired verification code")
)

var (
	otpIPRateLimitScript = redis.NewScript(`
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local windowSec = tonumber(ARGV[2])
local count = redis.call('INCR', key)
if count == 1 then
	redis.call('EXPIRE', key, windowSec)
end
if count > limit then
	local ttl = redis.call('TTL', key)
	if ttl < 1 then ttl = windowSec end
	return {0, ttl}
end
return {1, 0}
`)

	otpEmailLimitAndCooldownScript = redis.NewScript(`
local cooldownKey = KEYS[1]
local emailLimitKey = KEYS[2]
local cooldownSec = tonumber(ARGV[1])
local emailLimit = tonumber(ARGV[2])
local windowSec = tonumber(ARGV[3])

local cdTtl = redis.call('TTL', cooldownKey)
if cdTtl > 0 then
	return {0, cdTtl}
end

local current = tonumber(redis.call('GET', emailLimitKey) or '0')
if current >= emailLimit then
	local ttl = redis.call('TTL', emailLimitKey)
	if ttl < 1 then ttl = windowSec end
	return {2, ttl}
end

local nextCount = redis.call('INCR', emailLimitKey)
if nextCount == 1 then
	redis.call('EXPIRE', emailLimitKey, windowSec)
end
redis.call('SET', cooldownKey, '1', 'EX', cooldownSec)
return {1, 0}
`)

	otpConsumeScript = redis.NewScript(`
local hashKey = KEYS[1]
local attemptsKey = KEYS[2]
local expectedHash = ARGV[1]
local stored = redis.call('GET', hashKey)
if not stored or stored ~= expectedHash then
	return 0
end
redis.call('DEL', hashKey, attemptsKey)
return 1
`)
)

type AuthClaims struct {
	UserID uuid.UUID   `json:"user_id"`
	Role   domain.Role `json:"role"`
	jwt.RegisteredClaims
}

type AuthService struct {
	repo           domain.UserRepository
	jwtSecret      []byte
	tokenTTL       time.Duration
	googleClientID string
	googleVerifier TokenVerifier
	rdb            *redis.Client
	otpSecret      []byte
	emailSender    notification.EmailSender
}

func NewAuthService(repo domain.UserRepository, jwtSecret string) *AuthService {
	return &AuthService{
		repo:      repo,
		jwtSecret: []byte(jwtSecret),
		tokenTTL:  24 * time.Hour,
	}
}

// ConfigureGoogleAuth enables Google ID token verification for LoginWithGoogle.
func (s *AuthService) ConfigureGoogleAuth(clientID string, verifier TokenVerifier) {
	s.googleClientID = strings.TrimSpace(clientID)
	s.googleVerifier = verifier
}

// ConfigureOTP enables Redis-backed Email OTP sign-in. It refuses to reuse jwtSecret.
func (s *AuthService) ConfigureOTP(rdb *redis.Client, otpSecret string, sender notification.EmailSender) error {
	trimmed := strings.TrimSpace(otpSecret)
	if trimmed != "" && trimmed == string(s.jwtSecret) {
		return errors.New("OTP_SECRET must be distinct from JWT_SECRET")
	}
	s.rdb = rdb
	s.otpSecret = []byte(trimmed)
	s.emailSender = sender
	return nil
}

func (s *AuthService) Register(ctx context.Context, name, email, password string, role domain.Role) (*domain.User, string, error) {
	normalizedEmail := strings.TrimSpace(strings.ToLower(email))
	trimmedName := strings.TrimSpace(name)
	normalizedRole := domain.Role(strings.TrimSpace(strings.ToUpper(string(role))))
	if normalizedRole == "" {
		normalizedRole = domain.RoleCustomer
	}
	if normalizedRole != domain.RoleCustomer && normalizedRole != domain.RolePartner {
		return nil, "", ErrInvalidRegistrationRole
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", fmt.Errorf("hash password: %w", err)
	}

	user := &domain.User{
		Name:          trimmedName,
		Email:         normalizedEmail,
		PasswordHash:  string(hash),
		Role:          normalizedRole,
		AuthProvider:  domain.AuthProviderLocal,
		EmailVerified: false,
	}

	if err := s.repo.Create(ctx, user); err != nil {
		return nil, "", err
	}

	token, err := s.generateToken(user)
	if err != nil {
		return nil, "", err
	}

	return user, token, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*domain.User, string, error) {
	normalizedEmail := strings.TrimSpace(strings.ToLower(email))

	user, err := s.repo.GetByEmail(ctx, normalizedEmail)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, "", domain.ErrInvalidCredentials
		}
		return nil, "", err
	}

	if user.PasswordHash == "" {
		return nil, "", domain.ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", domain.ErrInvalidCredentials
	}

	token, err := s.generateToken(user)
	if err != nil {
		return nil, "", err
	}

	return user, token, nil
}

func (s *AuthService) GetProfile(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return s.repo.GetByID(ctx, userID)
}

func (s *AuthService) UpdateProfile(ctx context.Context, userID uuid.UUID, name, currentPassword, newPassword string) (*domain.User, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, errors.New("name is required")
	}

	var passwordHash *string
	if newPassword != "" {
		if len(newPassword) < 8 || len(newPassword) > 72 {
			return nil, errors.New("new password must be between 8 and 72 characters")
		}
		existing, err := s.repo.GetByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if existing.PasswordHash == "" {
			return nil, domain.ErrInvalidCredentials
		}
		if err := bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(currentPassword)); err != nil {
			return nil, domain.ErrInvalidCredentials
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}
		h := string(hash)
		passwordHash = &h
	}

	return s.repo.UpdateProfile(ctx, userID, trimmedName, passwordHash)
}

func (s *AuthService) EnsureAdminSeed(ctx context.Context, name, email, password string) error {
	normalizedEmail := strings.TrimSpace(strings.ToLower(email))
	if normalizedEmail == "" || password == "" {
		return nil
	}
	if _, err := s.repo.GetByEmail(ctx, normalizedEmail); err == nil {
		return nil
	} else if !errors.Is(err, domain.ErrUserNotFound) {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	admin := &domain.User{
		Name:          strings.TrimSpace(name),
		Email:         normalizedEmail,
		PasswordHash:  string(hash),
		Role:          domain.RolePlatformAdmin,
		AuthProvider:  domain.AuthProviderLocal,
		EmailVerified: true,
	}
	if err := s.repo.Create(ctx, admin); err != nil && !errors.Is(err, domain.ErrEmailAlreadyExists) {
		return err
	}
	return nil
}

// LoginWithGoogle verifies a Google ID token and either logs into an existing
// account (linking google_sub by verified email without overwriting role or
// password_hash) or creates a new CUSTOMER account.
func (s *AuthService) LoginWithGoogle(ctx context.Context, idToken string) (*domain.User, string, error) {
	if s.googleClientID == "" || s.googleVerifier == nil {
		return nil, "", ErrGoogleAuthNotConfigured
	}
	trimmedToken := strings.TrimSpace(idToken)
	if trimmedToken == "" {
		return nil, "", ErrInvalidGoogleToken
	}

	payload, err := s.googleVerifier.Verify(ctx, trimmedToken, s.googleClientID)
	if err != nil || payload == nil {
		return nil, "", ErrInvalidGoogleToken
	}

	sub := strings.TrimSpace(payload.Sub)
	email := strings.ToLower(strings.TrimSpace(payload.Email))
	if sub == "" || email == "" || !payload.EmailVerified {
		return nil, "", ErrGoogleEmailNotVerified
	}

	// 1. Existing user already linked by Google subject ID.
	if user, err := s.repo.GetByGoogleSub(ctx, sub); err == nil {
		token, tokErr := s.generateToken(user)
		if tokErr != nil {
			return nil, "", tokErr
		}
		return user, token, nil
	} else if !errors.Is(err, domain.ErrUserNotFound) {
		return nil, "", err
	}

	// 2. Existing user matching verified Google email -> link without overwriting role/password_hash.
	if existing, err := s.repo.GetByEmail(ctx, email); err == nil {
		if existing.GoogleSub != nil && *existing.GoogleSub != sub {
			return nil, "", domain.ErrGoogleAccountConflict
		}
		linked, linkErr := s.repo.LinkGoogleAccount(ctx, existing.ID, sub)
		if linkErr != nil {
			return nil, "", linkErr
		}
		token, tokErr := s.generateToken(linked)
		if tokErr != nil {
			return nil, "", tokErr
		}
		return linked, token, nil
	} else if !errors.Is(err, domain.ErrUserNotFound) {
		return nil, "", err
	}

	// 3. New Google user -> create CUSTOMER account with NULL password_hash.
	name := strings.TrimSpace(payload.Name)
	if name == "" {
		name = defaultDisplayNameFromEmail(email)
	}
	subCopy := sub
	newUser := &domain.User{
		Name:          name,
		Email:         email,
		PasswordHash:  "",
		Role:          domain.RoleCustomer,
		AuthProvider:  domain.AuthProviderGoogle,
		EmailVerified: true,
		GoogleSub:     &subCopy,
	}

	if err := s.repo.Create(ctx, newUser); err != nil {
		if errors.Is(err, domain.ErrEmailAlreadyExists) {
			if existing, getErr := s.repo.GetByGoogleSub(ctx, sub); getErr == nil {
				token, tokErr := s.generateToken(existing)
				if tokErr != nil {
					return nil, "", tokErr
				}
				return existing, token, nil
			}
		}
		return nil, "", err
	}

	token, err := s.generateToken(newUser)
	if err != nil {
		return nil, "", err
	}
	return newUser, token, nil
}

// SendOTP enforces Redis IP/email rate limits and resend cooldown, stores an
// HMAC-SHA256 hash of a crypto/rand 6-digit code in Redis (TTL 5m), and sends it.
func (s *AuthService) SendOTP(ctx context.Context, rawEmail, clientIP string) (time.Duration, error) {
	if len(s.otpSecret) == 0 || s.rdb == nil || s.emailSender == nil {
		return 0, ErrOTPNotConfigured
	}

	email, err := normalizeAndValidateEmail(rawEmail)
	if err != nil {
		return 0, err
	}

	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		ip = "unknown"
	}

	windowSec := int64(otpRateLimitWindow / time.Second)
	cooldownSec := int64(otpCooldownTTL / time.Second)

	ipRes, err := otpIPRateLimitScript.Run(ctx, s.rdb, []string{otpIPLimitKey(ip)}, otpMaxIPRequests, windowSec).Int64Slice()
	if err != nil {
		return 0, fmt.Errorf("check otp ip rate limit: %w", err)
	}
	if len(ipRes) == 2 && ipRes[0] == 0 {
		return time.Duration(ipRes[1]) * time.Second, ErrOTPRateLimited
	}

	cooldownKey := otpCooldownKey(email)
	emailLimitKey := otpEmailLimitKey(email)
	emailRes, err := otpEmailLimitAndCooldownScript.Run(
		ctx,
		s.rdb,
		[]string{cooldownKey, emailLimitKey},
		cooldownSec,
		otpMaxEmailRequests,
		windowSec,
	).Int64Slice()
	if err != nil {
		return 0, fmt.Errorf("check otp email rate limit: %w", err)
	}
	if len(emailRes) == 2 {
		switch emailRes[0] {
		case 0:
			return time.Duration(emailRes[1]) * time.Second, ErrOTPCooldown
		case 2:
			return time.Duration(emailRes[1]) * time.Second, ErrOTPRateLimited
		}
	}

	code, err := generateSixDigitOTP()
	if err != nil {
		return 0, fmt.Errorf("generate otp code: %w", err)
	}

	hashHex := hex.EncodeToString(s.computeOTPHash(email, code))
	hashKey := otpHashKey(email)
	attemptsKey := otpAttemptsKey(email)

	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, hashKey, hashHex, otpTTL)
	pipe.Set(ctx, attemptsKey, 0, otpTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		_ = s.rdb.Del(context.Background(), cooldownKey).Err()
		return 0, fmt.Errorf("store otp hash: %w", err)
	}

	if err := s.emailSender.SendOTP(ctx, email, code); err != nil {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.rdb.Del(cleanCtx, hashKey, attemptsKey, cooldownKey).Err()
		return 0, fmt.Errorf("send otp email: %w", err)
	}

	return 0, nil
}

// VerifyOTP enforces a 5-attempt lockout, constant-time HMAC-SHA256 matching,
// and atomic one-time deletion, then finds or creates a verified CUSTOMER user.
func (s *AuthService) VerifyOTP(ctx context.Context, rawEmail, rawCode string) (*domain.User, string, error) {
	if len(s.otpSecret) == 0 || s.rdb == nil {
		return nil, "", ErrOTPNotConfigured
	}

	email, err := normalizeAndValidateEmail(rawEmail)
	if err != nil {
		return nil, "", err
	}

	code := strings.TrimSpace(rawCode)
	if !isSixDigitCode(code) {
		return nil, "", ErrInvalidOTPCode
	}

	hashKey := otpHashKey(email)
	attemptsKey := otpAttemptsKey(email)

	attempts, err := s.rdb.Incr(ctx, attemptsKey).Result()
	if err != nil {
		return nil, "", fmt.Errorf("increment otp attempts: %w", err)
	}
	if attempts == 1 {
		_ = s.rdb.Expire(ctx, attemptsKey, otpTTL).Err()
	}
	if attempts > otpMaxVerifyAttempts {
		_ = s.rdb.Del(ctx, hashKey).Err()
		return nil, "", ErrOTPTooManyAttempts
	}

	storedHex, err := s.rdb.Get(ctx, hashKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, "", ErrOTPInvalidOrExpired
		}
		return nil, "", fmt.Errorf("fetch otp hash: %w", err)
	}

	storedHash, err := hex.DecodeString(storedHex)
	if err != nil {
		return nil, "", ErrOTPInvalidOrExpired
	}

	expectedHash := s.computeOTPHash(email, code)
	if !hmac.Equal(storedHash, expectedHash) {
		return nil, "", ErrOTPInvalidOrExpired
	}

	consumed, err := otpConsumeScript.Run(ctx, s.rdb, []string{hashKey, attemptsKey}, storedHex).Int64()
	if err != nil {
		return nil, "", fmt.Errorf("consume otp: %w", err)
	}
	if consumed != 1 {
		return nil, "", ErrOTPInvalidOrExpired
	}

	user, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if !errors.Is(err, domain.ErrUserNotFound) {
			return nil, "", err
		}
		user = &domain.User{
			Name:          defaultDisplayNameFromEmail(email),
			Email:         email,
			PasswordHash:  "",
			Role:          domain.RoleCustomer,
			AuthProvider:  domain.AuthProviderOTP,
			EmailVerified: true,
		}
		if createErr := s.repo.Create(ctx, user); createErr != nil {
			if errors.Is(createErr, domain.ErrEmailAlreadyExists) {
				user, err = s.repo.GetByEmail(ctx, email)
				if err != nil {
					return nil, "", err
				}
			} else {
				return nil, "", createErr
			}
		}
	}

	if !user.EmailVerified {
		if updated, markErr := s.repo.MarkEmailVerified(ctx, user.ID); markErr == nil {
			user = updated
		}
	}

	token, err := s.generateToken(user)
	if err != nil {
		return nil, "", err
	}
	return user, token, nil
}

func (s *AuthService) computeOTPHash(email, code string) []byte {
	mac := hmac.New(sha256.New, s.otpSecret)
	mac.Write([]byte(email + ":" + code))
	return mac.Sum(nil)
}

func generateSixDigitOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func normalizeAndValidateEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func isSixDigitCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

func defaultDisplayNameFromEmail(email string) string {
	local, _, found := strings.Cut(email, "@")
	if !found || strings.TrimSpace(local) == "" {
		return "CineBook User"
	}
	if len(local) > 200 {
		return local[:200]
	}
	return local
}

func otpIPLimitKey(ip string) string       { return "rl:otp:ip:" + ip }
func otpEmailLimitKey(email string) string { return "rl:otp:email:" + email }
func otpCooldownKey(email string) string   { return "otp:cooldown:" + email }
func otpHashKey(email string) string       { return "otp:hash:" + email }
func otpAttemptsKey(email string) string   { return "otp:attempts:" + email }

func (s *AuthService) ValidateToken(tokenString string) (*AuthClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &AuthClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*AuthClaims)
	if !ok {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

func (s *AuthService) generateToken(user *domain.User) (string, error) {
	now := time.Now().UTC()
	claims := AuthClaims{
		UserID: user.ID,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.tokenTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("sign jwt: %w", err)
	}

	return signed, nil
}

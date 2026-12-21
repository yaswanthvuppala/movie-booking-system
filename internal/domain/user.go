package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	AuthProviderLocal  = "local"
	AuthProviderGoogle = "google"
	AuthProviderOTP    = "otp"
)

var (
	ErrEmailAlreadyExists    = errors.New("email already exists")
	ErrUserNotFound          = errors.New("user not found")
	ErrInvalidCredentials    = errors.New("invalid email or password")
	ErrGoogleAccountConflict = errors.New("email is already linked to a different Google account")
)

type User struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"-"`
	Role          Role      `json:"role"`
	AuthProvider  string    `json:"auth_provider"`
	EmailVerified bool      `json:"email_verified"`
	GoogleSub     *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
}

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByGoogleSub(ctx context.Context, googleSub string) (*User, error)
	LinkGoogleAccount(ctx context.Context, id uuid.UUID, googleSub string) (*User, error)
	MarkEmailVerified(ctx context.Context, id uuid.UUID) (*User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, name string, passwordHash *string) (*User, error)
}

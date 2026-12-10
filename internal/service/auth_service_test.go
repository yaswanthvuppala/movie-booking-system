package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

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

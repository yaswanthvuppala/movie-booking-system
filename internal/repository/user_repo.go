package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"movie-booking-system/internal/domain"
)

const userSelectColumns = `id, name, email, COALESCE(password_hash, ''), role, auth_provider, email_verified, google_sub, created_at`

type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

func scanUser(row pgx.Row) (*domain.User, error) {
	var user domain.User
	err := row.Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&user.AuthProvider,
		&user.EmailVerified,
		&user.GoogleSub,
		&user.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepo) Create(ctx context.Context, user *domain.User) error {
	authProvider := strings.TrimSpace(user.AuthProvider)
	if authProvider == "" {
		authProvider = domain.AuthProviderLocal
	}

	const query = `
		INSERT INTO users (name, email, password_hash, role, auth_provider, email_verified, google_sub)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7)
		RETURNING id, auth_provider, created_at`

	err := r.pool.QueryRow(
		ctx,
		query,
		user.Name,
		user.Email,
		user.PasswordHash,
		string(user.Role),
		authProvider,
		user.EmailVerified,
		user.GoogleSub,
	).Scan(&user.ID, &user.AuthProvider, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if strings.Contains(pgErr.ConstraintName, "google_sub") {
				return domain.ErrGoogleAccountConflict
			}
			return domain.ErrEmailAlreadyExists
		}
		return fmt.Errorf("create user: %w", err)
	}

	return nil
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `SELECT ` + userSelectColumns + ` FROM users WHERE email = $1`
	user, err := scanUser(r.pool.QueryRow(ctx, query, email))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return user, nil
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	query := `SELECT ` + userSelectColumns + ` FROM users WHERE id = $1`
	user, err := scanUser(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return user, nil
}

func (r *UserRepo) GetByGoogleSub(ctx context.Context, googleSub string) (*domain.User, error) {
	query := `SELECT ` + userSelectColumns + ` FROM users WHERE google_sub = $1`
	user, err := scanUser(r.pool.QueryRow(ctx, query, googleSub))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("get user by google_sub: %w", err)
	}
	return user, nil
}

func (r *UserRepo) LinkGoogleAccount(ctx context.Context, id uuid.UUID, googleSub string) (*domain.User, error) {
	query := `
		UPDATE users
		SET google_sub = $2,
		    email_verified = true
		WHERE id = $1
		  AND (google_sub IS NULL OR google_sub = $2)
		RETURNING ` + userSelectColumns

	user, err := scanUser(r.pool.QueryRow(ctx, query, id, googleSub))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrGoogleAccountConflict
		}
		if errors.Is(err, pgx.ErrNoRows) {
			if _, lookupErr := r.GetByID(ctx, id); lookupErr == nil {
				return nil, domain.ErrGoogleAccountConflict
			} else if errors.Is(lookupErr, domain.ErrUserNotFound) {
				return nil, domain.ErrUserNotFound
			} else {
				return nil, lookupErr
			}
		}
		return nil, fmt.Errorf("link google account: %w", err)
	}
	return user, nil
}

func (r *UserRepo) MarkEmailVerified(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	query := `
		UPDATE users
		SET email_verified = true
		WHERE id = $1
		RETURNING ` + userSelectColumns

	user, err := scanUser(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("mark email verified: %w", err)
	}
	return user, nil
}

func (r *UserRepo) UpdateProfile(ctx context.Context, id uuid.UUID, name string, passwordHash *string) (*domain.User, error) {
	query := `
		UPDATE users
		SET name = $2,
		    password_hash = COALESCE($3, password_hash)
		WHERE id = $1
		RETURNING ` + userSelectColumns

	user, err := scanUser(r.pool.QueryRow(ctx, query, id, name, passwordHash))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("update user profile: %w", err)
	}
	return user, nil
}

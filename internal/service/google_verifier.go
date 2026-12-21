package service

import (
	"context"
	"fmt"

	"google.golang.org/api/idtoken"
)

// TokenPayload contains the verified identity claims extracted from a Google ID token.
type TokenPayload struct {
	Sub           string
	Email         string
	EmailVerified bool
	Name          string
}

// TokenVerifier verifies external OIDC ID tokens (mockable in unit tests).
type TokenVerifier interface {
	Verify(ctx context.Context, idToken, audience string) (*TokenPayload, error)
}

// GoogleTokenVerifier verifies Google ID tokens using google.golang.org/api/idtoken.
type GoogleTokenVerifier struct{}

// NewGoogleTokenVerifier creates a production Google ID token verifier.
func NewGoogleTokenVerifier() *GoogleTokenVerifier {
	return &GoogleTokenVerifier{}
}

func (v *GoogleTokenVerifier) Verify(ctx context.Context, idToken, audience string) (*TokenPayload, error) {
	payload, err := idtoken.Validate(ctx, idToken, audience)
	if err != nil {
		return nil, fmt.Errorf("validate google id token: %w", err)
	}

	email, _ := payload.Claims["email"].(string)
	emailVerified, _ := payload.Claims["email_verified"].(bool)
	name, _ := payload.Claims["name"].(string)

	return &TokenPayload{
		Sub:           payload.Subject,
		Email:         email,
		EmailVerified: emailVerified,
		Name:          name,
	}, nil
}


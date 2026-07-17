package auth

import (
	"context"
	"errors"
	"strings"
)

var ErrInvalidToken = errors.New("invalid bearer token")

type Claims struct {
	Subject string
	Email   string
	Role    string
}

type Verifier interface {
	Verify(context.Context, string) (Claims, error)
}

type VerifierFunc func(context.Context, string) (Claims, error)

func (verify VerifierFunc) Verify(ctx context.Context, token string) (Claims, error) {
	return verify(ctx, token)
}

type StaticVerifier struct {
	Tokens map[string]Claims
}

func (verifier StaticVerifier) Verify(_ context.Context, token string) (Claims, error) {
	claims, ok := verifier.Tokens[token]
	if !ok || strings.TrimSpace(claims.Subject) == "" {
		return Claims{}, ErrInvalidToken
	}
	return claims, nil
}

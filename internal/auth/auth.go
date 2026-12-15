// Package auth verifies Supabase access tokens (JWTs) and carries the
// authenticated user ID through the request context.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Supabase puts this audience on tokens of signed-in users.
const audience = "authenticated"

var ErrInvalidToken = errors.New("invalid token")

// Verifier checks a token's signature and claims and returns the user ID.
type Verifier struct {
	keyFunc jwt.Keyfunc
	parser  *jwt.Parser
}

// NewJWKSVerifier verifies tokens signed with the project's asymmetric
// signing keys (the Supabase default), fetched from the project's JWKS
// endpoint and refreshed in the background until ctx is cancelled.
func NewJWKSVerifier(ctx context.Context, supabaseURL string) (*Verifier, error) {
	base := strings.TrimRight(supabaseURL, "/") + "/auth/v1"
	jwks, err := keyfunc.NewDefaultCtx(ctx, []string{base + "/.well-known/jwks.json"})
	if err != nil {
		return nil, fmt.Errorf("load JWKS: %w", err)
	}
	return &Verifier{
		keyFunc: jwks.Keyfunc,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"ES256", "RS256"}),
			jwt.WithIssuer(base),
			jwt.WithAudience(audience),
			jwt.WithExpirationRequired(),
		),
	}, nil
}

// NewSecretVerifier verifies HS256 tokens signed with a shared secret: the
// legacy Supabase JWT secret, or a local secret used with cmd/devtoken.
func NewSecretVerifier(secret string) *Verifier {
	key := []byte(secret)
	return &Verifier{
		keyFunc: func(*jwt.Token) (any, error) { return key, nil },
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"HS256"}),
			jwt.WithAudience(audience),
			jwt.WithExpirationRequired(),
		),
	}
}

// Verify returns the user ID (the token's "sub" claim) of a valid token.
func (v *Verifier) Verify(tokenString string) (uuid.UUID, error) {
	var claims jwt.RegisteredClaims
	if _, err := v.parser.ParseWithClaims(tokenString, &claims, v.keyFunc); err != nil {
		return uuid.Nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: subject is not a user ID", ErrInvalidToken)
	}
	return id, nil
}

type ctxKey struct{}

// UserID returns the authenticated user set by Middleware.
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(ctxKey{}).(uuid.UUID)
	return id, ok
}

// WithUserID returns a context carrying the given user ID.
func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// Middleware rejects requests without a valid "Authorization: Bearer" token
// and stores the user ID in the request context for the next handler.
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			unauthorized(w)
			return
		}
		id, err := v.Verify(token)
		if err != nil {
			unauthorized(w)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithUserID(r.Context(), id)))
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
}

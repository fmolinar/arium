package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/pkg/response"
)

type contextKey string

const (
	userIDKey   contextKey = "userID"
	userRoleKey contextKey = "userRole"
)

const tokenTTL = 24 * time.Hour

// RoleAdmin is the role claim admin routes require. It matches user.RoleAdmin,
// which this package can't import.
const RoleAdmin = "admin"

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// NewToken issues a signed JWT identifying userID, carrying role as a custom claim.
func NewToken(cfg config.Config, userID, role string) (string, error) {
	now := time.Now()

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
		},
	})

	return token.SignedString([]byte(cfg.JWTSecret))
}

// Auth validates the Bearer token on each request and attaches the subject
// and role to the request context. Requests without a valid token are rejected.
func Auth(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || raw == "" {
				response.Error(w, http.StatusUnauthorized, "missing or invalid authorization header")
				return
			}

			parsed, err := parseToken(cfg, raw)
			if err != nil {
				response.Error(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}

			next.ServeHTTP(w, r.WithContext(withClaims(r.Context(), parsed)))
		})
	}
}

// OptionalAuth is Auth for public routes that show more to signed-in users: a
// valid token is attached to the context like Auth does, and a missing or
// invalid one leaves the request anonymous instead of rejecting it.
func OptionalAuth(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && raw != "" {
				if parsed, err := parseToken(cfg, raw); err == nil {
					r = r.WithContext(withClaims(r.Context(), parsed))
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func parseToken(cfg config.Config, raw string) (*claims, error) {
	parsed := &claims{}

	token, err := jwt.ParseWithClaims(raw, parsed, func(*jwt.Token) (any, error) {
		return []byte(cfg.JWTSecret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}))
	if err != nil {
		return nil, err
	}
	if !token.Valid || parsed.Subject == "" {
		return nil, jwt.ErrTokenInvalidClaims
	}

	return parsed, nil
}

func withClaims(ctx context.Context, c *claims) context.Context {
	ctx = context.WithValue(ctx, userIDKey, c.Subject)

	return context.WithValue(ctx, userRoleKey, c.Role)
}

// RequireRole rejects requests whose token doesn't carry role. It must run
// after Auth.
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got, _ := UserRole(r.Context()); got != role {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDKey).(string)
	return id, ok
}

func UserRole(ctx context.Context) (string, bool) {
	role, ok := ctx.Value(userRoleKey).(string)
	return role, ok
}

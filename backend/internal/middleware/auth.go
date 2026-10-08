package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/apikeys"
)

type contextKey string

const (
	UserContextKey contextKey = "authenticated_user"
)

// AuthenticatedUser holds verified identity claims extracted from Supabase JWT or Hashed API Key
type AuthenticatedUser struct {
	ID        string    `json:"sub"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Scopes    []string  `json:"scopes,omitempty"`
	KeyPrefix string    `json:"key_prefix,omitempty"` // First 12 chars if authenticated via API key
	ExpiresAt time.Time `json:"-"`
}

// TokenClaims represents the standard Supabase Auth JWT payload structure
type TokenClaims struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Role  string `json:"role"`
	Exp   int64  `json:"exp"`
	Iss   string `json:"iss"`
}

// AuthMiddlewareConfig defines verification secrets and services
type AuthMiddlewareConfig struct {
	JWTSecret     string
	ApiKeyService apikeys.Service
	RateLimiter   *RateLimiter
}

// AuthMiddleware validates Supabase JWT Bearer tokens or Hashed API Keys
type AuthMiddleware struct {
	cfg AuthMiddlewareConfig
}

// NewAuthMiddleware initializes authentication middleware
func NewAuthMiddleware(cfg AuthMiddlewareConfig) *AuthMiddleware {
	return &AuthMiddleware{cfg: cfg}
}

// Handler intercepts HTTP requests to validate bearer tokens or X-API-Key headers
func (m *AuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Check for API Key in X-API-Key header or Authorization: Bearer vfy_...
		var rawAPIKey string
		if xKey := r.Header.Get("X-API-Key"); xKey != "" {
			rawAPIKey = strings.TrimSpace(xKey)
		} else if authHeader := r.Header.Get("Authorization"); authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				candidate := strings.TrimSpace(parts[1])
				if strings.HasPrefix(candidate, "vfy_") {
					rawAPIKey = candidate
				}
			}
		}

		if rawAPIKey != "" {
			if m.cfg.ApiKeyService == nil {
				RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "API key authentication service not configured")
				return
			}

			meta, err := m.cfg.ApiKeyService.VerifyKey(r.Context(), rawAPIKey, "")
			if err != nil {
				if err == apikeys.ErrKeyRevoked {
					RespondErrorCode(w, r, http.StatusUnauthorized, "KEY_REVOKED", "API key has been revoked")
					return
				}
				if err == apikeys.ErrKeyExpired {
					RespondErrorCode(w, r, http.StatusUnauthorized, "KEY_EXPIRED", "API key has expired")
					return
				}
				RespondErrorCode(w, r, http.StatusUnauthorized, "INVALID_KEY", "Invalid API key")
				return
			}

			// Per-key rate limiting (keyed by prefix without exposing full secret)
			if m.cfg.RateLimiter != nil {
				allowed, remaining, reset := m.cfg.RateLimiter.allow("apikey:" + meta.KeyPrefix)
				w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", m.cfg.RateLimiter.rpm))
				w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
				w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", reset))
				if !allowed {
					w.Header().Set("Retry-After", "60")
					RespondErrorCode(w, r, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Rate limit exceeded for this API key")
					return
				}
			}

			// Safe audit log without secret leak
			slog.Info("api_key_authenticated",
				"method", r.Method,
				"path", r.URL.Path,
				"user_id", meta.UserID,
				"key_prefix", meta.KeyPrefix,
				"client_ip", r.RemoteAddr,
			)

			user := &AuthenticatedUser{
				ID:        meta.UserID,
				Email:     meta.UserID + "@apikey.local",
				Role:      "api_key",
				Scopes:    meta.Scopes,
				KeyPrefix: meta.KeyPrefix,
			}

			ctx := context.WithValue(r.Context(), UserContextKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// 2. Fall back to standard JWT Bearer Token verification
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Missing Authorization header or X-API-Key")
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid Authorization header format. Expected 'Bearer <token>' or 'X-API-Key'")
			return
		}

		tokenString := strings.TrimSpace(parts[1])
		user, err := m.VerifyToken(tokenString)
		if err != nil {
			RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired authentication token: "+err.Error())
			return
		}

		// Inject verified user into context
		ctx := context.WithValue(r.Context(), UserContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireScope verifies that an authenticated user has the requested permission scope
func (m *AuthMiddleware) RequireScope(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := GetUserFromContext(r.Context())
			if !ok || user == nil {
				RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
				return
			}

			if len(user.Scopes) > 0 {
				hasScope := false
				for _, s := range user.Scopes {
					if s == scope || s == "*" {
						hasScope = true
						break
					}
				}
				if !hasScope {
					RespondErrorCode(w, r, http.StatusForbidden, "INSUFFICIENT_SCOPE", "Forbidden: API key lacks required scope '"+scope+"'")
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// VerifyToken validates JWT signature (HS256) and expiration
func (m *AuthMiddleware) VerifyToken(tokenString string) (*AuthenticatedUser, error) {
	segments := strings.Split(tokenString, ".")
	if len(segments) != 3 {
		return nil, errors.New("malformed JWT token")
	}

	headerB64, payloadB64, signatureB64 := segments[0], segments[1], segments[2]

	// 1. Signature Verification (JWTSecret must be configured and valid)
	if m.cfg.JWTSecret == "" {
		return nil, errors.New("server JWT secret is not configured; token verification unavailable")
	}

	signingInput := headerB64 + "." + payloadB64
	mac := hmac.New(sha256.New, []byte(m.cfg.JWTSecret))
	mac.Write([]byte(signingInput))
	expectedSig := mac.Sum(nil)

	actualSig, err := base64.RawURLEncoding.DecodeString(signatureB64)
	if err != nil {
		return nil, errors.New("invalid signature encoding")
	}

	if !hmac.Equal(expectedSig, actualSig) {
		return nil, errors.New("invalid token signature")
	}

	// 2. Decode Payload
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, errors.New("invalid payload base64 encoding")
	}

	var claims TokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("failed to parse token claims")
	}

	if claims.Sub == "" {
		return nil, errors.New("missing subject (sub) claim")
	}

	// 3. Expiration Check
	if claims.Exp > 0 && time.Now().Unix() > claims.Exp {
		return nil, errors.New("token has expired")
	}

	return &AuthenticatedUser{
		ID:        claims.Sub,
		Email:     claims.Email,
		Role:      claims.Role,
		ExpiresAt: time.Unix(claims.Exp, 0),
	}, nil
}

// GetUserFromContext retrieves authenticated user claims from context
func GetUserFromContext(ctx context.Context) (*AuthenticatedUser, bool) {
	user, ok := ctx.Value(UserContextKey).(*AuthenticatedUser)
	return user, ok && user != nil
}

func httpError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error":   http.StatusText(status),
		"message": message,
		"status":  status,
	})
}

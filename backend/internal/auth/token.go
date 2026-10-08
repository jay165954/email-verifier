package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Errors returned during authentication checks
var (
	ErrInvalidToken = errors.New("invalid authentication token")
	ErrTokenExpired = errors.New("authentication token has expired")
	ErrMissingSub   = errors.New("missing subject claim in token")
	ErrMalformedJWT = errors.New("malformed JWT structure")
)

// AuthenticatedUser contains verified identity information from Supabase Auth
type AuthenticatedUser struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
}

// TokenClaims represents standard Supabase JWT payload claims
type TokenClaims struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Role  string `json:"role"`
	Exp   int64  `json:"exp"`
	Iss   string `json:"iss,omitempty"`
}

// TokenVerifier defines the interface for verifying auth tokens
type TokenVerifier interface {
	VerifyToken(tokenString string) (*AuthenticatedUser, error)
}

// JWTVerifier verifies HS256 tokens using the Supabase JWT secret
type JWTVerifier struct {
	secret []byte
}

// NewJWTVerifier initializes a JWTVerifier instance
func NewJWTVerifier(secret string) *JWTVerifier {
	return &JWTVerifier{secret: []byte(secret)}
}

// VerifyToken decodes, validates signature and expiration of JWT
func (v *JWTVerifier) VerifyToken(tokenString string) (*AuthenticatedUser, error) {
	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		return nil, ErrMalformedJWT
	}

	headerB64, payloadB64, signatureB64 := parts[0], parts[1], parts[2]

	// 1. Signature Verification
	if len(v.secret) > 0 {
		signingInput := headerB64 + "." + payloadB64
		mac := hmac.New(sha256.New, v.secret)
		mac.Write([]byte(signingInput))
		expectedSig := mac.Sum(nil)

		actualSig, err := base64.RawURLEncoding.DecodeString(signatureB64)
		if err != nil {
			return nil, ErrInvalidToken
		}

		if !hmac.Equal(expectedSig, actualSig) {
			return nil, ErrInvalidToken
		}
	}

	// 2. Decode payload
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, ErrInvalidToken
	}

	var claims TokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, ErrInvalidToken
	}

	if claims.Sub == "" {
		return nil, ErrMissingSub
	}

	// 3. Expiration Check
	if claims.Exp > 0 && time.Now().Unix() > claims.Exp {
		return nil, ErrTokenExpired
	}

	role := claims.Role
	if role == "" {
		role = "authenticated"
	}

	return &AuthenticatedUser{
		ID:        claims.Sub,
		Email:     claims.Email,
		Role:      role,
		ExpiresAt: time.Unix(claims.Exp, 0),
	}, nil
}

// GenerateTestToken creates a signed HS256 JWT for unit testing
func GenerateTestToken(sub, email, role string, secret string, ttl time.Duration) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

	claims := TokenClaims{
		Sub:   sub,
		Email: email,
		Role:  role,
		Exp:   time.Now().Add(ttl).Unix(),
		Iss:   "supabase-test",
	}

	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)

	signingInput := header + "." + payload
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return fmt.Sprintf("%s.%s.%s", header, payload, sig), nil
}

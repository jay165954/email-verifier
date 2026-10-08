package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testJWTSecret = "super-secret-test-jwt-key-minimum-32-chars-long"

// helper function to create a test JWT token
func createTestToken(sub, email, role string, exp int64, secret string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims := TokenClaims{
		Sub:   sub,
		Email: email,
		Role:  role,
		Exp:   exp,
		Iss:   "https://example.supabase.co/auth/v1",
	}
	payloadBytes, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)

	signingInput := header + "." + payload
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return header + "." + payload + "." + signature
}

func TestAuthMiddleware_ValidToken(t *testing.T) {
	mw := NewAuthMiddleware(AuthMiddlewareConfig{JWTSecret: testJWTSecret})
	futureExp := time.Now().Add(1 * time.Hour).Unix()
	token := createTestToken("usr_12345", "test@example.com", "user", futureExp, testJWTSecret)

	nextCalled := false
	handler := mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetUserFromContext(r.Context())
		if !ok || user == nil {
			t.Fatal("expected authenticated user in context")
		}
		if user.ID != "usr_12345" {
			t.Errorf("expected user ID 'usr_12345', got '%s'", user.ID)
		}
		if user.Email != "test@example.com" {
			t.Errorf("expected user email 'test@example.com', got '%s'", user.Email)
		}
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/v1/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if !nextCalled {
		t.Fatal("expected next handler to be called")
	}
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestAuthMiddleware_MissingHeader(t *testing.T) {
	mw := NewAuthMiddleware(AuthMiddlewareConfig{JWTSecret: testJWTSecret})
	handler := mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be invoked")
	}))

	req := httptest.NewRequest("GET", "/api/v1/protected", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 for missing header, got %d", w.Code)
	}
}

func TestAuthMiddleware_ExpiredToken(t *testing.T) {
	mw := NewAuthMiddleware(AuthMiddlewareConfig{JWTSecret: testJWTSecret})
	pastExp := time.Now().Add(-1 * time.Hour).Unix()
	token := createTestToken("usr_expired", "expired@example.com", "user", pastExp, testJWTSecret)

	handler := mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be invoked for expired token")
	}))

	req := httptest.NewRequest("GET", "/api/v1/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 for expired token, got %d", w.Code)
	}
}

func TestAuthMiddleware_InvalidSignature(t *testing.T) {
	mw := NewAuthMiddleware(AuthMiddlewareConfig{JWTSecret: testJWTSecret})
	token := createTestToken("usr_tampered", "tampered@example.com", "user", time.Now().Add(1*time.Hour).Unix(), "wrong-secret-key")

	handler := mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be invoked for bad signature")
	}))

	req := httptest.NewRequest("GET", "/api/v1/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 for bad signature, got %d", w.Code)
	}
}

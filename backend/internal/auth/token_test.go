package auth

import (
	"testing"
	"time"
)

func TestJWTVerifier(t *testing.T) {
	secret := "test-secret-key-32-characters-min!!"
	verifier := NewJWTVerifier(secret)

	t.Run("Valid token", func(t *testing.T) {
		token, err := GenerateTestToken("usr_123", "alice@example.com", "authenticated", secret, 1*time.Hour)
		if err != nil {
			t.Fatalf("failed to generate token: %v", err)
		}

		user, err := verifier.VerifyToken(token)
		if err != nil {
			t.Fatalf("expected valid token, got err: %v", err)
		}

		if user.ID != "usr_123" {
			t.Errorf("expected ID usr_123, got %s", user.ID)
		}
		if user.Email != "alice@example.com" {
			t.Errorf("expected email alice@example.com, got %s", user.Email)
		}
		if user.Role != "authenticated" {
			t.Errorf("expected role authenticated, got %s", user.Role)
		}
	})

	t.Run("Expired token", func(t *testing.T) {
		token, err := GenerateTestToken("usr_123", "alice@example.com", "authenticated", secret, -1*time.Hour)
		if err != nil {
			t.Fatalf("failed to generate token: %v", err)
		}

		_, err = verifier.VerifyToken(token)
		if err == nil {
			t.Fatalf("expected token expired error, got nil")
		}
		if err != ErrTokenExpired {
			t.Errorf("expected ErrTokenExpired, got %v", err)
		}
	})

	t.Run("Tampered signature", func(t *testing.T) {
		token, err := GenerateTestToken("usr_123", "alice@example.com", "authenticated", "wrong-secret", 1*time.Hour)
		if err != nil {
			t.Fatalf("failed to generate token: %v", err)
		}

		_, err = verifier.VerifyToken(token)
		if err == nil {
			t.Fatalf("expected signature mismatch error, got nil")
		}
	})

	t.Run("Malformed token", func(t *testing.T) {
		_, err := verifier.VerifyToken("not-a-jwt")
		if err != ErrMalformedJWT {
			t.Errorf("expected ErrMalformedJWT, got %v", err)
		}
	})
}

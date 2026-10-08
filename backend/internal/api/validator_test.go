package api

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateEmail(t *testing.T) {
	tests := []struct {
		email string
		valid bool
	}{
		{"user@example.com", true},
		{"alice.smith+filter@sub.domain.co.uk", true},
		{"invalid-email", false},
		{"@no-user.com", false},
		{"user@.com", false},
		{"user@domain", false},
		{"", false},
		{"   ", false},
	}

	for _, tc := range tests {
		err := ValidateEmail(tc.email)
		if tc.valid && err != nil {
			t.Errorf("expected %q to be valid, got err: %v", tc.email, err)
		}
		if !tc.valid && err == nil {
			t.Errorf("expected %q to be invalid, got nil err", tc.email)
		}
	}
}

func TestValidateRequired(t *testing.T) {
	if err := ValidateRequired("", "name"); err == nil {
		t.Errorf("expected error for empty field")
	}
	if err := ValidateRequired("  ", "name"); err == nil {
		t.Errorf("expected error for whitespace field")
	}
	if err := ValidateRequired("valid", "name"); err != nil {
		t.Errorf("expected valid, got err: %v", err)
	}
}

func TestDecodeAndValidateJSON(t *testing.T) {
	type SamplePayload struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}

	t.Run("Valid JSON", func(t *testing.T) {
		body := `{"name":"John","email":"john@example.com"}`
		req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
		var p SamplePayload
		if err := DecodeAndValidateJSON(req, 1024, &p); err != nil {
			t.Fatalf("expected valid JSON, got err: %v", err)
		}
		if p.Name != "John" || p.Email != "john@example.com" {
			t.Errorf("unexpected parsed payload: %+v", p)
		}
	})

	t.Run("Unknown fields rejected", func(t *testing.T) {
		body := `{"name":"John","email":"john@example.com","extra":"not-allowed"}`
		req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
		var p SamplePayload
		if err := DecodeAndValidateJSON(req, 1024, &p); err == nil {
			t.Fatalf("expected error for unknown fields, got nil")
		}
	})

	t.Run("Empty body", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/test", strings.NewReader(""))
		var p SamplePayload
		if err := DecodeAndValidateJSON(req, 1024, &p); err == nil {
			t.Fatalf("expected error for empty body, got nil")
		}
	})
}

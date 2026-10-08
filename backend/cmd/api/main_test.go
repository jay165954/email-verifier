package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/models"
)

func TestBuildServer(t *testing.T) {
	cfg := &config.Config{
		Environment:            "test",
		Port:                   "9090",
		DatabaseURL:            "postgresql://postgres:postgres@localhost:5432/verifier_db?sslmode=disable",
		SupabaseURL:            "https://example.supabase.co",
		SupabaseServiceRoleKey: "secret_service_role_key_never_leak",
		AppURL:                 "https://example.com",
		APIURL:                 "https://api.example.com",
		CORSOrigins:            []string{"https://example.com"},
		JWTSecret:              "super-secret-jwt-key-minimum-32-chars-long",
		RateLimitRPM:           500,
	}

	server, db := buildServer(cfg, nil)
	if server == nil {
		t.Fatal("expected server to be initialized, got nil")
	}
	if server.Addr != ":9090" {
		t.Errorf("expected server addr :9090, got %s", server.Addr)
	}
	if db == nil {
		t.Fatal("expected database to be initialized, got nil")
	}

	// Test /health endpoint via server handler
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	server.Handler.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !apiResp.Success {
		t.Errorf("expected success true")
	}
}

func TestRootEndpoint(t *testing.T) {
	cfg := config.Load()
	server, _ := buildServer(cfg, nil)

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()

	server.Handler.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}

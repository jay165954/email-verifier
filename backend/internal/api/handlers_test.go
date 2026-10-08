package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/apikeys"
	"github.com/emailverifierpro/backend/pkg/queue"
)

func setupTestRouter() (http.Handler, string) {
	jwtSecret := "super-secret-jwt-key-minimum-32-chars-long"
	cfg := &config.Config{
		Environment:            "test",
		Port:                   "8080",
		DatabaseURL:            "postgresql://postgres:postgres@localhost:5432/verifier_db?sslmode=disable",
		SupabaseURL:            "https://example.supabase.co",
		SupabaseServiceRoleKey: "secret_service_role_key_never_leak",
		AppURL:                 "https://example.com",
		APIURL:                 "https://api.example.com",
		CORSOrigins:            []string{"https://example.com", "http://localhost:3000"},
		JWTSecret:              jwtSecret,
		RateLimitRPM:           1000,
	}

	db := database.NewClient(cfg.DatabaseURL)
	userSvc := services.NewUserService(db)
	apiKeySvc := apikeys.NewService(nil)
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitRPM)
	authMw := middleware.NewAuthMiddleware(middleware.AuthMiddlewareConfig{
		JWTSecret:     jwtSecret,
		ApiKeyService: apiKeySvc,
		RateLimiter:   rateLimiter,
	})

	router := NewRouter(RouterConfig{
		Config:         cfg,
		Database:       db,
		UserService:    userSvc,
		ApiKeyService:  apiKeySvc,
		AuthMiddleware: authMw,
		RateLimiter:    rateLimiter,
		Logger:         nil,
	})

	return router, jwtSecret
}

func TestHealthHandler(t *testing.T) {
	router, _ := setupTestRouter()

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	// Verify request ID header is set
	if reqID := resp.Header.Get("X-Request-ID"); reqID == "" {
		t.Errorf("expected X-Request-ID header to be present")
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !apiResp.Success {
		t.Errorf("expected success true, got false")
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var health models.HealthStatus
	_ = json.Unmarshal(dataBytes, &health)

	if health.Status != "healthy" {
		t.Errorf("expected health status 'healthy', got %s", health.Status)
	}
	if health.Service != "email-verifier-api" {
		t.Errorf("expected service 'email-verifier-api', got %s", health.Service)
	}
	if health.Environment != "test" {
		t.Errorf("expected environment 'test', got %s", health.Environment)
	}

	// Verify secret was not leaked
	respString := string(dataBytes)
	if stringContains(respString, "secret_service_role_key_never_leak") {
		t.Fatalf("CRITICAL SECURITY VIOLATION: SUPABASE_SERVICE_ROLE_KEY leaked in health response!")
	}
}

func TestMeHandler_Unauthenticated(t *testing.T) {
	router, _ := setupTestRouter()

	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized without auth header, got %d", resp.StatusCode)
	}
}

func TestMeHandler_InvalidToken(t *testing.T) {
	router, _ := setupTestRouter()

	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer invalid-tampered-token")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for invalid token, got %d", resp.StatusCode)
	}
}

func TestMeHandler_Authenticated(t *testing.T) {
	router, jwtSecret := setupTestRouter()

	validToken, err := auth.GenerateTestToken(
		"usr_valid_123",
		"dev@example.com",
		"authenticated",
		jwtSecret,
		1*time.Hour,
	)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+validToken)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !apiResp.Success {
		t.Errorf("expected success true, got false")
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var user models.User
	_ = json.Unmarshal(dataBytes, &user)

	if user.ID != "usr_valid_123" {
		t.Errorf("expected user ID usr_valid_123, got %s", user.ID)
	}
	if user.Email != "dev@example.com" {
		t.Errorf("expected email dev@example.com, got %s", user.Email)
	}
	if user.Credits <= 0 {
		t.Errorf("expected credits > 0, got %d", user.Credits)
	}
}

func TestNotFound(t *testing.T) {
	router, _ := setupTestRouter()

	req := httptest.NewRequest("GET", "/non-existent-route", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}

	var errResp models.ErrorResponse
	if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
		t.Fatalf("failed to decode 404 error response: %v", err)
	}

	if errResp.Success {
		t.Errorf("expected success false on error")
	}
	if errResp.Status != 404 {
		t.Errorf("expected status 404, got %d", errResp.Status)
	}
}

func TestHealthHandler_RedisOutage_GracefulDegradation(t *testing.T) {
	cfg := &config.Config{Environment: "test"}
	db := database.NewClient("postgres://test")
	mockRedis := queue.NewMockRedisClient()

	// 1. When Redis is healthy
	healthH := HealthHandler(cfg, db, mockRedis)
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	healthH(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var apiResp models.APIResponse
	_ = json.NewDecoder(resp.Body).Decode(&apiResp)
	dataBytes, _ := json.Marshal(apiResp.Data)
	var health models.HealthStatus
	_ = json.Unmarshal(dataBytes, &health)

	if health.Status != "healthy" {
		t.Errorf("expected healthy, got %s", health.Status)
	}
	if health.Components["redis"] != "healthy" {
		t.Errorf("expected redis component healthy, got %s", health.Components["redis"])
	}

	// 2. SIMULATE REDIS OUTAGE: disconnect redis
	mockRedis.SetConnected(false)

	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/health", nil)
	healthH(w2, req2)

	resp2 := w2.Result()
	// CRITICAL INVARIANT: API MUST NOT CRASH ON REDIS OUTAGE! Returns HTTP 200 with degraded status
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected HTTP 200 even during Redis outage, got %d", resp2.StatusCode)
	}

	var apiResp2 models.APIResponse
	_ = json.NewDecoder(resp2.Body).Decode(&apiResp2)
	dataBytes2, _ := json.Marshal(apiResp2.Data)
	var health2 models.HealthStatus
	_ = json.Unmarshal(dataBytes2, &health2)

	if health2.Status != "degraded" {
		t.Errorf("expected status 'degraded' during outage, got %s", health2.Status)
	}
	if health2.Components["redis"] != "unreachable" {
		t.Errorf("expected redis component 'unreachable', got %s", health2.Components["redis"])
	}
}

func stringContains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || (len(s) > 0 && len(substr) > 0 && indexOf(s, substr) >= 0))
}

func indexOf(s, substr string) int {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

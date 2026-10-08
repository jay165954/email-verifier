package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/internal/verifier"
)

type apiTestMockDNS struct {
	mxRecords map[string][]*net.MX
}

func (m *apiTestMockDNS) LookupMX(ctx context.Context, name string) ([]*net.MX, error) {
	name = strings.TrimSuffix(name, ".")
	if recs, ok := m.mxRecords[name]; ok {
		return recs, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name}
}

func (m *apiTestMockDNS) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("192.0.2.1")}, nil
}

type apiTestMockSMTP struct{}

func (m *apiTestMockSMTP) ProbeMailbox(ctx context.Context, host string, port int, fromEmail, toEmail string) (*verifier.SMTPResponse, error) {
	if strings.Contains(toEmail, "verify_probe_") || strings.Contains(toEmail, "probe_nonexistent_") {
		return &verifier.SMTPResponse{Code: 550, Rejected: true, Message: "550 User unknown"}, nil
	}
	if strings.Contains(toEmail, "rejected") {
		return &verifier.SMTPResponse{Code: 550, Rejected: true, Message: "550 Mailbox not found"}, nil
	}
	return &verifier.SMTPResponse{Code: 250, Deliverable: true, Message: "250 OK recipient valid"}, nil
}

func setupVerifyTestRouter() (http.Handler, services.VerificationService, services.UserService, string) {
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
		RateLimitRPM:           10000,
	}

	db := database.NewClient(cfg.DatabaseURL)

	dns := &apiTestMockDNS{
		mxRecords: map[string][]*net.MX{
			"company.com": {
				{Host: "mail.company.com.", Pref: 10},
			},
			"example.com": {
				{Host: "mail.example.com.", Pref: 10},
			},
			"mailinator.com": {
				{Host: "mail.mailinator.com.", Pref: 10},
			},
		},
	}
	smtp := &apiTestMockSMTP{}
	pipeline := verifier.NewPipeline(verifier.PipelineConfig{
		DNSResolver: dns,
		SMTPProber:  smtp,
		FromEmail:   "verify@test.com",
		HeloDomain:  "test.com",
		Timeout:     500 * time.Millisecond,
	})

	verifySvc := services.NewVerificationService(services.VerificationServiceConfig{
		Database: db,
		Pipeline: pipeline,
	})

	userSvc := services.NewUserService(db)
	userSvc.SetVerificationService(verifySvc)

	authMw := middleware.NewAuthMiddleware(middleware.AuthMiddlewareConfig{
		JWTSecret: jwtSecret,
	})
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitRPM)

	router := NewRouter(RouterConfig{
		Config:              cfg,
		Database:            db,
		UserService:         userSvc,
		VerificationService: verifySvc,
		AuthMiddleware:      authMw,
		RateLimiter:         rateLimiter,
		Logger:              nil,
	})

	return router, verifySvc, userSvc, jwtSecret
}

func generateTestToken(secret, userID, email, role string) string {
	token, _ := auth.GenerateTestToken(userID, email, role, secret, 1*time.Hour)
	return token
}

func TestVerifyHandler_Unauthenticated(t *testing.T) {
	router, verifySvc, _, _ := setupVerifyTestRouter()

	body := []byte(`{"email":"user@example.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", resp.StatusCode)
	}

	var errResp models.ErrorResponse
	if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errResp.Success {
		t.Errorf("expected success = false")
	}

	// Verify credits were NOT deducted
	balance, _ := verifySvc.GetCredits(context.Background(), "any-user")
	if balance != 100 {
		t.Errorf("credits must remain untouched on 401")
	}
}

func TestVerifyHandler_MethodNotAllowed(t *testing.T) {
	router, _, _, secret := setupVerifyTestRouter()
	token := generateTestToken(secret, "user-mna", "mna@example.com", "authenticated")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/verify", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", resp.StatusCode)
	}
}

func TestVerifyHandler_InputValidation_ZeroCreditLoss(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-input-val"
	token := generateTestToken(secret, userID, "user@example.com", "authenticated")

	testCases := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"malformed json", `{"email": `},
		{"missing email field", `{}`},
		{"empty email string", `{"email": ""}`},
		{"whitespace email", `{"email": "    "}`},
		{"email exceeding max length", `{"email": "` + strings.Repeat("a", 255) + `@example.com"}`},
		{"email with newline injection", `{"email": "alex\r\n@example.com"}`},
		{"email with null byte", `{"email": "alex\x00@example.com"}`},
		{"email with whitespace inside", `{"email": "alex smith@example.com"}`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			resp := w.Result()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request for %s, got %d", tc.name, resp.StatusCode)
			}

			var errResp models.ErrorResponse
			_ = json.NewDecoder(resp.Body).Decode(&errResp)
			if errResp.Success {
				t.Errorf("expected success = false")
			}

			// CRITICAL INVARIANT: Zero credits deducted on validation failure
			balance, _ := verifySvc.GetCredits(context.Background(), userID)
			if balance != 100 {
				t.Fatalf("CRITICAL: Credit deducted on input validation failure (%s)! Balance: %d", tc.name, balance)
			}
		})
	}
}

func TestVerifyHandler_InsufficientCredits_ZeroCreditLoss(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-poor"
	token := generateTestToken(secret, userID, "poor@example.com", "authenticated")

	// Set balance to 0
	verifySvc.SetCredits(userID, 0)

	body := []byte(`{"email":"alex@company.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("expected 402 Payment Required, got %d", resp.StatusCode)
	}

	var errResp models.ErrorResponse
	_ = json.NewDecoder(resp.Body).Decode(&errResp)
	if errResp.Status != http.StatusPaymentRequired {
		t.Errorf("expected status 402 in body, got %d", errResp.Status)
	}
	if !strings.Contains(strings.ToLower(errResp.Message), "insufficient") {
		t.Errorf("expected message to mention insufficient credits, got: %s", errResp.Message)
	}

	// Balance must remain 0
	balance, _ := verifySvc.GetCredits(context.Background(), userID)
	if balance != 0 {
		t.Fatalf("balance changed from 0 to %d", balance)
	}
}

func TestVerifyHandler_Success_AllRequiredFieldsIncluded(t *testing.T) {
	router, verifySvc, userSvc, secret := setupVerifyTestRouter()
	userID := "user-success"
	token := generateTestToken(secret, userID, "success@example.com", "authenticated")

	body := []byte(`{"email":"alex@company.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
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
		t.Fatalf("expected success = true")
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var verifyResp models.SingleVerificationResponse
	if err := json.Unmarshal(dataBytes, &verifyResp); err != nil {
		t.Fatalf("failed to unmarshal SingleVerificationResponse: %v", err)
	}

	// Verify ALL 13 required fields specified in user prompt:
	// 1. email
	if verifyResp.Email != "alex@company.com" {
		t.Errorf("expected email 'alex@company.com', got '%s'", verifyResp.Email)
	}
	// 2. status
	if verifyResp.Status != "deliverable" {
		t.Errorf("expected status 'deliverable', got '%s'", verifyResp.Status)
	}
	// 3. score
	if verifyResp.Score <= 0 || verifyResp.Score > 100 {
		t.Errorf("expected score between 1 and 100, got %d", verifyResp.Score)
	}
	// 4. risk_level
	if verifyResp.RiskLevel != "low" {
		t.Errorf("expected risk_level 'low', got '%s'", verifyResp.RiskLevel)
	}
	// 5. reason
	if verifyResp.Reason == "" {
		t.Errorf("expected non-empty reason")
	}
	// 6. checks
	if len(verifyResp.Checks) == 0 {
		t.Fatalf("expected checks to be non-empty")
	}
	for i, check := range verifyResp.Checks {
		if check.Name == "" {
			t.Errorf("check %d missing Name", i)
		}
		if check.Status == "" {
			t.Errorf("check %d missing Status", i)
		}
	}
	// 7. domain
	if verifyResp.Domain != "company.com" {
		t.Errorf("expected domain 'company.com', got '%s'", verifyResp.Domain)
	}
	// 8. provider
	if verifyResp.Provider == "" {
		t.Errorf("expected provider to be populated")
	}
	// 9. is_disposable
	if verifyResp.IsDisposable {
		t.Errorf("expected is_disposable = false for company.com")
	}
	// 10. is_role
	if verifyResp.IsRole {
		t.Errorf("expected is_role = false for alex")
	}
	// 11. is_catch_all
	if verifyResp.IsCatchAll {
		t.Errorf("expected is_catch_all = false")
	}
	// 12. verified_at
	if verifyResp.VerifiedAt.IsZero() {
		t.Errorf("expected verified_at to be non-zero")
	}
	// 13. verification_duration
	if verifyResp.VerificationDuration <= 0 {
		t.Errorf("expected verification_duration > 0, got %f", verifyResp.VerificationDuration)
	}

	// Verify credit deduction
	balance, _ := verifySvc.GetCredits(context.Background(), userID)
	if balance != 99 {
		t.Fatalf("expected balance 99, got %d", balance)
	}

	// Verify UserService.GetCredits and GetUserProfile also reflect balance 99
	userCredits, _ := userSvc.GetCredits(context.Background(), userID)
	if userCredits != 99 {
		t.Fatalf("expected userSvc credits 99, got %d", userCredits)
	}
}

func TestVerifyHandler_Idempotency_NoDoubleDeduction(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-idemp-api"
	token := generateTestToken(secret, userID, "idemp@example.com", "authenticated")
	idempKey := "idemp-key-req-999"

	// Request 1: Fresh verification
	body := []byte(`{"email":"alex@company.com"}`)
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req1.Header.Set("Authorization", "Bearer "+token)
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Idempotency-Key", idempKey)
	w1 := httptest.NewRecorder()

	router.ServeHTTP(w1, req1)

	resp1 := w1.Result()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("request 1 failed with status %d", resp1.StatusCode)
	}
	if w1.Header().Get("Idempotency-Replayed") == "true" {
		t.Errorf("expected request 1 NOT to have Idempotency-Replayed header")
	}

	balanceAfterFirst, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfterFirst != 99 {
		t.Fatalf("expected balance 99 after first request, got %d", balanceAfterFirst)
	}

	// Request 2: REPLAY with IDENTICAL Idempotency-Key
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Idempotency-Key", idempKey)
	w2 := httptest.NewRecorder()

	router.ServeHTTP(w2, req2)

	resp2 := w2.Result()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("request 2 failed with status %d", resp2.StatusCode)
	}
	if w2.Header().Get("Idempotency-Replayed") != "true" {
		t.Errorf("expected request 2 to have Idempotency-Replayed header = true")
	}

	// CRITICAL INVARIANT: DO NOT DEDUCT MORE THAN ONCE FOR THE SAME IDEMPOTENCY KEY
	balanceAfterSecond, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfterSecond != 99 {
		t.Fatalf("CRITICAL VIOLATION: Double deduction on same idempotency key! Balance: %d (expected 99)", balanceAfterSecond)
	}

	// Request 3: Different idempotency key -> deducts second credit
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req3.Header.Set("Authorization", "Bearer "+token)
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Idempotency-Key", "different-key-111")
	w3 := httptest.NewRecorder()

	router.ServeHTTP(w3, req3)

	resp3 := w3.Result()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("request 3 failed with status %d", resp3.StatusCode)
	}

	balanceAfterThird, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfterThird != 98 {
		t.Fatalf("expected balance 98 after new key, got %d", balanceAfterThird)
	}
}

func TestVerifyHandler_DisposableAndRoleDetection(t *testing.T) {
	router, _, _, secret := setupVerifyTestRouter()
	userID := "user-types"
	token := generateTestToken(secret, userID, "types@example.com", "authenticated")

	// 1. Test Disposable email: temp@mailinator.com
	bodyDisp := []byte(`{"email":"temp@mailinator.com"}`)
	reqDisp := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(bodyDisp))
	reqDisp.Header.Set("Authorization", "Bearer "+token)
	reqDisp.Header.Set("Content-Type", "application/json")
	wDisp := httptest.NewRecorder()

	router.ServeHTTP(wDisp, reqDisp)

	var apiRespDisp models.APIResponse
	_ = json.NewDecoder(wDisp.Result().Body).Decode(&apiRespDisp)
	dataBytes, _ := json.Marshal(apiRespDisp.Data)
	var respDisp models.SingleVerificationResponse
	_ = json.Unmarshal(dataBytes, &respDisp)

	if !respDisp.IsDisposable {
		t.Errorf("expected is_disposable = true for mailinator.com")
	}

	// 2. Test Role account: support@company.com
	bodyRole := []byte(`{"email":"support@company.com"}`)
	reqRole := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(bodyRole))
	reqRole.Header.Set("Authorization", "Bearer "+token)
	reqRole.Header.Set("Content-Type", "application/json")
	wRole := httptest.NewRecorder()

	router.ServeHTTP(wRole, reqRole)

	var apiRespRole models.APIResponse
	_ = json.NewDecoder(wRole.Result().Body).Decode(&apiRespRole)
	dataRoleBytes, _ := json.Marshal(apiRespRole.Data)
	var respRole models.SingleVerificationResponse
	_ = json.Unmarshal(dataRoleBytes, &respRole)

	if !respRole.IsRole {
		t.Errorf("expected is_role = true for support@company.com")
	}
}

func TestVerifyHandler_ConcurrentRequestsSameIdempotencyKey(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-concurrent-api"
	token := generateTestToken(secret, userID, "conc@example.com", "authenticated")
	sharedKey := "concurrent-race-key"
	concurrentCalls := 5

	var wg sync.WaitGroup
	wg.Add(concurrentCalls)

	statusCodes := make([]int, concurrentCalls)

	for i := 0; i < concurrentCalls; i++ {
		idx := i
		go func() {
			defer wg.Done()
			body := []byte(`{"email":"alex@company.com"}`)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", sharedKey)
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)
			statusCodes[idx] = w.Result().StatusCode
		}()
	}

	wg.Wait()

	for i, code := range statusCodes {
		if code != http.StatusOK {
			t.Errorf("call %d returned status %d, expected 200", i, code)
		}
	}

	// CRITICAL INVARIANT: Exactly 1 credit deducted across concurrent requests with same idempotency key
	balance, _ := verifySvc.GetCredits(context.Background(), userID)
	if balance != 99 {
		t.Fatalf("CRITICAL CONCURRENCY RACE: Expected balance 99, got %d", balance)
	}
}

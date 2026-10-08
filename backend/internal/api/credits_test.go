package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/credits"
)

func TestCreditsHandler_GetBalance(t *testing.T) {
	router, jwtSecret := setupTestRouter()

	// 1. Unauthenticated request -> 401
	reqUnauth := httptest.NewRequest("GET", "/api/v1/credits", nil)
	wUnauth := httptest.NewRecorder()
	router.ServeHTTP(wUnauth, reqUnauth)
	if wUnauth.Result().StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", wUnauth.Result().StatusCode)
	}

	// 2. Authenticated request -> 200 with 100 default credits
	token, _ := auth.GenerateTestToken("usr_credits_1", "user1@example.com", "user", jwtSecret, 1*time.Hour)
	req := httptest.NewRequest("GET", "/api/v1/credits", nil)
	req.Header.Set("Authorization", "Bearer "+token)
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
		t.Errorf("expected success true")
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var account credits.CreditAccount
	if err := json.Unmarshal(dataBytes, &account); err != nil {
		t.Fatalf("failed to unmarshal account: %v", err)
	}

	if account.Balance != 100 {
		t.Errorf("expected 100 balance, got %d", account.Balance)
	}
}

func TestCreditsHandler_GetPackages(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_pkg_test", "pkg@example.com", "user", jwtSecret, 1*time.Hour)

	req := httptest.NewRequest("GET", "/api/v1/credits/packages", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var apiResp models.APIResponse
	_ = json.NewDecoder(resp.Body).Decode(&apiResp)
	dataMap, ok := apiResp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map in apiResp.Data, got %T", apiResp.Data)
	}
	packages, ok := dataMap["packages"].([]interface{})
	if !ok || len(packages) < 3 {
		t.Fatalf("expected at least 3 authorized packages in catalog, got %v", packages)
	}
}

func TestCreditEstimateHandler_StrictServerCalculation(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_estimate_test", "est@example.com", "user", jwtSecret, 1*time.Hour)

	body, _ := json.Marshal(map[string]int{"email_count": 250})
	req := httptest.NewRequest("POST", "/api/v1/credits/estimate", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var apiResp models.APIResponse
	_ = json.NewDecoder(resp.Body).Decode(&apiResp)
	dataBytes, _ := json.Marshal(apiResp.Data)
	var est credits.BulkEstimateResponse
	_ = json.Unmarshal(dataBytes, &est)

	if est.EmailCount != 250 {
		t.Errorf("expected 250 emails, got %d", est.EmailCount)
	}
	if est.RequiredCredits != 250 {
		t.Errorf("expected 250 required credits, got %d", est.RequiredCredits)
	}
	// Initial balance is 100, so shortfall should be 150
	if est.Shortfall != 150 {
		t.Errorf("expected 150 shortfall, got %d", est.Shortfall)
	}
	if est.HasSufficientCredits != false {
		t.Errorf("expected HasSufficientCredits to be false")
	}
}

func TestCreditPurchaseHandler(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_buyer_test", "buyer@example.com", "user", jwtSecret, 1*time.Hour)

	// 1. Purchase valid Growth Pack
	body, _ := json.Marshal(map[string]string{
		"package_id":        "growth_25k",
		"payment_reference": "stripe_pi_test_99",
	})
	req := httptest.NewRequest("POST", "/api/v1/credits/purchase", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var apiResp models.APIResponse
	_ = json.NewDecoder(resp.Body).Decode(&apiResp)
	dataBytes, _ := json.Marshal(apiResp.Data)
	var buyResp credits.PurchaseResponse
	_ = json.Unmarshal(dataBytes, &buyResp)

	if !buyResp.Success {
		t.Errorf("expected success")
	}
	if buyResp.CreditsAdded != 25000 {
		t.Errorf("expected 25000 credits added, got %d", buyResp.CreditsAdded)
	}
	if buyResp.NewBalance != 25100 { // 100 default + 25000
		t.Errorf("expected 25100 new balance, got %d", buyResp.NewBalance)
	}

	// 2. Reject untrusted package ID (Client cannot tamper with credit amount)
	tamperedBody, _ := json.Marshal(map[string]string{
		"package_id": "malicious_free_million_credits",
	})
	reqTampered := httptest.NewRequest("POST", "/api/v1/credits/purchase", bytes.NewReader(tamperedBody))
	reqTampered.Header.Set("Authorization", "Bearer "+token)
	reqTampered.Header.Set("Content-Type", "application/json")
	wTampered := httptest.NewRecorder()
	router.ServeHTTP(wTampered, reqTampered)

	if wTampered.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for unrecognized package, got %d", wTampered.Result().StatusCode)
	}

	// 3. Verify transaction ledger record exists
	reqTx := httptest.NewRequest("GET", "/api/v1/credits/transactions", nil)
	reqTx.Header.Set("Authorization", "Bearer "+token)
	wTx := httptest.NewRecorder()
	router.ServeHTTP(wTx, reqTx)

	if wTx.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for transactions, got %d", wTx.Result().StatusCode)
	}

	var apiRespTx models.APIResponse
	_ = json.NewDecoder(wTx.Body).Decode(&apiRespTx)
	dataTx, ok := apiRespTx.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map in apiRespTx.Data, got %T", apiRespTx.Data)
	}
	total, ok := dataTx["total"].(float64)
	if !ok || total < 2 { // 1 signup bonus + 1 purchase
		t.Errorf("expected at least 2 transactions in audit ledger, got %v", dataTx["total"])
	}
}

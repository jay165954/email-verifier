package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/models"
)

func TestVerificationFreshnessAndReverifyFlow(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-freshness-flow"
	token := generateTestToken(secret, userID, "fresh@example.com", "authenticated")

	// Set initial balance to 50
	verifySvc.SetCredits(userID, 50)

	// Step 1: Initial verification of "sarah@company.com"
	body1 := []byte(`{"email":"sarah@company.com"}`)
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body1))
	req1.Header.Set("Authorization", "Bearer "+token)
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()

	router.ServeHTTP(w1, req1)

	if w1.Result().StatusCode != http.StatusOK {
		t.Fatalf("step 1 failed with status %d: %s", w1.Result().StatusCode, w1.Body.String())
	}

	var apiResp1 models.APIResponse
	_ = json.NewDecoder(w1.Result().Body).Decode(&apiResp1)
	data1, _ := json.Marshal(apiResp1.Data)
	var resp1 models.SingleVerificationResponse
	_ = json.Unmarshal(data1, &resp1)

	if resp1.Freshness != "fresh" {
		t.Errorf("expected freshness 'fresh', got '%s'", resp1.Freshness)
	}
	if resp1.FreshnessAgeDays != 0 {
		t.Errorf("expected age 0 days, got %d", resp1.FreshnessAgeDays)
	}
	if resp1.IsCached {
		t.Errorf("expected is_cached = false on first run")
	}
	if resp1.CreditsDeducted != 1 {
		t.Errorf("expected credits_deducted = 1 on first run, got %d", resp1.CreditsDeducted)
	}

	balanceAfter1, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfter1 != 49 {
		t.Fatalf("expected balance 49, got %d", balanceAfter1)
	}

	// Step 2: Immediate re-check WITHOUT force_reverify
	// Must return cached fresh result with 0 credits deducted!
	body2 := []byte(`{"email":"sarah@company.com"}`)
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body2))
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()

	router.ServeHTTP(w2, req2)

	if w2.Result().StatusCode != http.StatusOK {
		t.Fatalf("step 2 failed with status %d", w2.Result().StatusCode)
	}

	var apiResp2 models.APIResponse
	_ = json.NewDecoder(w2.Result().Body).Decode(&apiResp2)
	data2, _ := json.Marshal(apiResp2.Data)
	var resp2 models.SingleVerificationResponse
	_ = json.Unmarshal(data2, &resp2)

	if !resp2.IsCached {
		t.Errorf("expected is_cached = true for immediate repeat query")
	}
	if resp2.CreditsDeducted != 0 {
		t.Errorf("expected credits_deducted = 0 for fresh cache replay, got %d", resp2.CreditsDeducted)
	}

	// CRITICAL: Verify balance remains 49 (NO unnecessary credit deduction)
	balanceAfter2, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfter2 != 49 {
		t.Fatalf("unnecessary credit deducted! Expected 49, got %d", balanceAfter2)
	}

	// Step 3: Explicit Force Reverification via POST /api/v1/verify
	body3 := []byte(`{"email":"sarah@company.com","force_reverify":true}`)
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body3))
	req3.Header.Set("Authorization", "Bearer "+token)
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()

	router.ServeHTTP(w3, req3)

	if w3.Result().StatusCode != http.StatusOK {
		t.Fatalf("step 3 failed with status %d", w3.Result().StatusCode)
	}

	var apiResp3 models.APIResponse
	_ = json.NewDecoder(w3.Result().Body).Decode(&apiResp3)
	data3, _ := json.Marshal(apiResp3.Data)
	var resp3 models.SingleVerificationResponse
	_ = json.Unmarshal(data3, &resp3)

	if resp3.IsCached {
		t.Errorf("expected is_cached = false when force_reverify = true")
	}
	if resp3.CreditsDeducted != 1 {
		t.Errorf("expected credits_deducted = 1 on forced reverification, got %d", resp3.CreditsDeducted)
	}

	balanceAfter3, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfter3 != 48 {
		t.Fatalf("expected balance 48 after forced reverification, got %d", balanceAfter3)
	}

	// Step 4: Reverify via POST /api/v1/verifications/{id}/reverify
	req4 := httptest.NewRequest(http.MethodPost, "/api/v1/verifications/"+resp3.ID+"/reverify", nil)
	req4.Header.Set("Authorization", "Bearer "+token)
	w4 := httptest.NewRecorder()

	router.ServeHTTP(w4, req4)

	if w4.Result().StatusCode != http.StatusOK {
		t.Fatalf("step 4 failed with status %d: %s", w4.Result().StatusCode, w4.Body.String())
	}

	var apiResp4 models.APIResponse
	_ = json.NewDecoder(w4.Result().Body).Decode(&apiResp4)
	data4, _ := json.Marshal(apiResp4.Data)
	var resp4 models.SingleVerificationResponse
	_ = json.Unmarshal(data4, &resp4)

	if resp4.Email != "sarah@company.com" {
		t.Errorf("expected reverified email 'sarah@company.com', got '%s'", resp4.Email)
	}
	if resp4.CreditsDeducted != 1 {
		t.Errorf("expected credits_deducted = 1 on reverify endpoint, got %d", resp4.CreditsDeducted)
	}

	balanceAfter4, _ := verifySvc.GetCredits(context.Background(), userID)
	if balanceAfter4 != 47 {
		t.Fatalf("expected balance 47 after reverify endpoint, got %d", balanceAfter4)
	}
}

func TestVerificationFreshnessAgingAndStalenessDisclaimers(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-staleness"
	token := generateTestToken(secret, userID, "stale@example.com", "authenticated")
	ctx := context.Background()

	verifySvc.SetCredits(userID, 100)

	// Create and seed a record that is 45 days old (stale)
	staleTime := time.Now().UTC().Add(-45 * 24 * time.Hour)
	resp, _, err := verifySvc.VerifyEmailWithOptions(ctx, userID, "old.lead@example.com", "", true)
	if err != nil {
		t.Fatalf("verification error: %v", err)
	}

	// Artificially age the verified_at timestamp to test freshness calculation and warnings
	resp.VerifiedAt = staleTime

	// Fetch via GET /api/v1/verifications/{id}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/verifications/"+resp.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("get record failed: %d", w.Result().StatusCode)
	}

	var apiResp models.APIResponse
	_ = json.NewDecoder(w.Result().Body).Decode(&apiResp)
	data, _ := json.Marshal(apiResp.Data)
	var detail models.SingleVerificationResponse
	_ = json.Unmarshal(data, &detail)

	if detail.Freshness != "stale" {
		t.Errorf("expected freshness 'stale' for 45-day-old record, got '%s'", detail.Freshness)
	}
	if detail.FreshnessAgeDays < 44 || detail.FreshnessAgeDays > 46 {
		t.Errorf("expected age ~45 days, got %d", detail.FreshnessAgeDays)
	}
	if detail.StalenessWarning == "" {
		t.Errorf("expected non-empty staleness warning for stale record")
	}
	if detail.AccuracyNotice == "" {
		t.Errorf("expected non-empty accuracy notice explaining temporal validity")
	}
	if !detail.NeedsReverification {
		t.Errorf("expected needs_reverification = true for stale record")
	}
}

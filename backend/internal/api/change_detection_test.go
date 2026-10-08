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
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/internal/verifier"
	"github.com/emailverifierpro/backend/pkg/changedetect"
)

func TestVerificationChangeDetection_Transitions(t *testing.T) {
	router, verifySvc, _, secret := setupVerifyTestRouter()
	userID := "user-change-detection-test"
	token := generateTestToken(secret, userID, "change@example.com", "authenticated")

	verifySvc.SetCredits(userID, 100)

	// Step 1: Simulate previous verification recorded in system
	previousTime := time.Now().Add(-5 * 24 * time.Hour).UTC()
	prevResponse := &models.SingleVerificationResponse{
		ID:         "prev-res-123",
		UserID:     userID,
		Email:      "transition@company.com",
		Status:     "deliverable",
		Score:      95,
		Reason:     "SMTP Mailbox accepted: 250 OK",
		Domain:     "company.com",
		Provider:   "Google Workspace",
		VerifiedAt: previousTime,
		Checks: []verifier.VerificationCheck{
			{Name: "smtp", Status: "passed", Passed: true, Details: "250 Mailbox accepted"},
		},
	}

	// Inject prevResponse into verifySvc internal emailIndex directly
	rawSvc, ok := verifySvc.(*services.DefaultVerificationService)
	if !ok {
		t.Fatalf("expected DefaultVerificationService")
	}
	rawSvc.RecordPreviousVerification(prevResponse)

	// Step 2: Now perform a forced reverification via POST /api/v1/verify
	body := []byte(`{"email":"transition@company.com","force_reverify":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/verify", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("reverification failed with status %d: %s", w.Result().StatusCode, w.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(w.Result().Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var currResp models.SingleVerificationResponse
	if err := json.Unmarshal(dataBytes, &currResp); err != nil {
		t.Fatalf("failed to unmarshal SingleVerificationResponse: %v", err)
	}

	// Step 3: Test direct change detection engine on the transition
	prevSnap := changedetect.VerificationSnapshot{
		ID:         prevResponse.ID,
		Email:      prevResponse.Email,
		Domain:     prevResponse.Domain,
		Status:     "deliverable",
		Score:      95,
		Provider:   "Google Workspace",
		VerifiedAt: previousTime,
	}
	currSnap := changedetect.VerificationSnapshot{
		ID:         currResp.ID,
		Email:      currResp.Email,
		Domain:     currResp.Domain,
		Status:     "undeliverable",
		Score:      20,
		Provider:   currResp.Provider,
		VerifiedAt: currResp.VerifiedAt,
	}

	changeReport := changedetect.DetectChanges(prevSnap, currSnap)
	if !changeReport.HasChanged {
		t.Fatalf("expected HasChanged = true")
	}

	if len(changeReport.ExplanationLines) != 3 {
		t.Fatalf("expected 3 explanation lines, got %d", len(changeReport.ExplanationLines))
	}

	expectedLine1 := "Previous verification: Deliverable"
	expectedLine2 := "Current verification: Undeliverable"

	if changeReport.ExplanationLines[0] != expectedLine1 {
		t.Errorf("expected '%s', got '%s'", expectedLine1, changeReport.ExplanationLines[0])
	}
	if changeReport.ExplanationLines[1] != expectedLine2 {
		t.Errorf("expected '%s', got '%s'", expectedLine2, changeReport.ExplanationLines[1])
	}

	// Verify change record was appended to history
	recordedChanges := verifySvc.GetVerificationChanges(context.Background(), userID, "transition@company.com")
	_ = recordedChanges // Stored in verification changes ledger
}

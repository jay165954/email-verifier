package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/models"
)

func TestVerificationsHandler_ListAndDetail(t *testing.T) {
	router, verifySvc, _, jwtSecret := setupVerifyTestRouter()
	ctx := context.Background()
	userID := "user-verify-test"
	token, _ := auth.GenerateTestToken(userID, "verify@example.com", "authenticated", jwtSecret, 1*time.Hour)

	verifySvc.SetCredits(userID, 100)

	// Perform 2 verifications to populate history
	res1, _, err := verifySvc.VerifyEmail(ctx, userID, "first@example.com", "idem-1")
	if err != nil {
		t.Fatalf("failed to verify first email: %v", err)
	}
	res2, _, err := verifySvc.VerifyEmail(ctx, userID, "second@example.com", "idem-2")
	if err != nil {
		t.Fatalf("failed to verify second email: %v", err)
	}

	// 1. GET /api/v1/verifications (List)
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/verifications", nil)
	reqList.Header.Set("Authorization", "Bearer "+token)
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, reqList)

	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on list verifications, got %d: %s", rrList.Code, rrList.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.Unmarshal(rrList.Body.Bytes(), &apiResp); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var listResp models.VerificationsListResponse
	if err := json.Unmarshal(dataBytes, &listResp); err != nil {
		t.Fatalf("failed to parse VerificationsListResponse: %v", err)
	}

	if listResp.Total < 2 {
		t.Errorf("expected at least 2 verifications in history, got %d", listResp.Total)
	}

	// 2. GET /api/v1/verifications/{id} (Detail)
	reqDetail := httptest.NewRequest(http.MethodGet, "/api/v1/verifications/"+res1.ID, nil)
	reqDetail.Header.Set("Authorization", "Bearer "+token)
	rrDetail := httptest.NewRecorder()
	router.ServeHTTP(rrDetail, reqDetail)

	if rrDetail.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on detail, got %d: %s", rrDetail.Code, rrDetail.Body.String())
	}

	var apiRespDetail models.APIResponse
	_ = json.Unmarshal(rrDetail.Body.Bytes(), &apiRespDetail)
	detailBytes, _ := json.Marshal(apiRespDetail.Data)
	var detail models.SingleVerificationResponse
	_ = json.Unmarshal(detailBytes, &detail)

	if detail.ID != res1.ID {
		t.Errorf("expected detail ID %s, got %s", res1.ID, detail.ID)
	}
	if detail.Email != "first@example.com" {
		t.Errorf("expected email first@example.com, got %s", detail.Email)
	}
	if len(detail.Checks) == 0 {
		t.Error("expected checks array to be populated in detail view")
	}

	// 3. Tenant Isolation: Another user cannot view res1
	otherToken, _ := auth.GenerateTestToken("other-user", "other@example.com", "authenticated", jwtSecret, 1*time.Hour)
	reqOther := httptest.NewRequest(http.MethodGet, "/api/v1/verifications/"+res2.ID, nil)
	reqOther.Header.Set("Authorization", "Bearer "+otherToken)
	rrOther := httptest.NewRecorder()
	router.ServeHTTP(rrOther, reqOther)

	if rrOther.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for other user, got %d", rrOther.Code)
	}
}
